import { ZitadelAuth } from "../../src/auth.ts";
import {
  ZitadelProjectId,
  ZitadelResourceUrl,
  ZitadelScope,
  ZitadelTeamId,
} from "../../src/identifier/identifier.ts";
import { ZitadelV4Dialect } from "../../src/dialect/dialect.ts";
import type { ZitadelAuthOptions } from "../../src/options.ts";
import { ZitadelFakeUser } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

const callback = "https://app.example.com/auth/callback";
const cookieOf = (cookies: readonly string[]) => cookies[0]?.split(";")[0] as string;

async function setup(options: ZitadelAuthOptions = {}) {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), {
    fetch: issuer.fetch,
    clock: issuer.clock,
    ...options,
  });
  const begin = async (start = {}) => {
    const redirect = await auth.login.start(start);
    const location = new URL(redirect.location);
    issuer.nonce = location.searchParams.get("nonce") as string;
    const state = location.searchParams.get("state") as string;
    const cookie = cookieOf(redirect.cookies);
    const answer = (query = `code=c&state=${state}`) =>
      new Request(`${callback}?${query}`, { headers: { cookie } });
    return { redirect, location, state, answer };
  };
  return { issuer, auth, begin };
}

async function fresh() {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), {
    fetch: issuer.fetch,
    clock: issuer.clock,
    dialect: new ZitadelV4Dialect(),
  });
  return { issuer, auth };
}

describe("Login", () => {
  it("keeps the internal parts out of the public module", async () => {
    const found = Object.keys(await import("../../src/login/index.ts"));
    for (const name of ["ZitadelAttemptCookie"]) {
      expect(found).not.toContain(name);
    }
  });
  it("starts with PKCE, state, nonce and the scopes", async () => {
    const { begin } = await setup({ dialect: new ZitadelV4Dialect() });
    const { location, redirect } = await begin({ team: "t1", loginHint: "a@b.c", prompt: "login" });
    const params = location.searchParams;
    expect(params.get("response_type")).toBe("code");
    expect(params.get("code_challenge_method")).toBe("S256");
    expect(params.get("scope")).toContain("openid offline_access");
    expect(params.get("scope")).toContain("urn:zitadel:iam:org:id:t1");
    expect(params.get("login_hint")).toBe("a@b.c");
    expect(params.get("prompt")).toBe("login");
    expect(redirect.cookies[0]).toMatch(/^__Host-zitadel-attempt=/);
    expect(redirect.cookies[0]).not.toContain(params.get("state"));
  });

  it.each([
    ["asks for offline_access by default", undefined, "openid offline_access"],
    ["replaces offline_access with the configured scopes", ["email"], "openid email"],
    ["keeps offline_access when it is configured", ["offline_access"], "openid offline_access"],
    ["keeps offline_access when the list is empty", [], "openid offline_access"],
  ])("%s", async (_name, scopes, expected) => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(
      { ...issuer.config(), scopes: scopes?.map((scope) => ZitadelScope.from(scope)) },
      { fetch: issuer.fetch, clock: issuer.clock },
    );
    const { location } = await auth.login.start({});
    const asked = new URL(location).searchParams.get("scope")?.split(" ") ?? [];
    expect(asked.filter((scope) => !scope.startsWith("urn:")).join(" ")).toBe(expected);
  });

  it("finishes and creates a session", async () => {
    const { auth, begin, issuer } = await setup();
    const { answer } = await begin({ returnTo: "/orders" });
    const result = await auth.login.finish(answer());
    expect(result.returnTo).toBe("/orders");
    expect(result.session.userId).toBe("user-1");
    expect(result.cookies.some((one) => one.startsWith("__Host-zitadel-session="))).toBe(true);
    expect(
      issuer.requests.find((one) => one.url.pathname === "/token")?.body.get("code_verifier"),
    ).toBeDefined();
  });

  it("takes the user and the team of the login", async () => {
    const { auth, begin, issuer } = await setup();
    issuer.logIn(ZitadelFakeUser.named("ada").inTeam(ZitadelTeamId.from("acme")));
    const { answer } = await begin();
    const { session } = await auth.login.finish(answer());
    expect([session.userId, session.team, session.serverSessionId]).toEqual([
      "ada",
      "acme",
      "session-of-ada",
    ]);
    expect(session.claims.nonce).toBeUndefined();
    expect(session.tokens.refreshToken).toBeDefined();
  });

  it("are the scopes of a session whose answer names none", async () => {
    const { auth, issuer, begin } = await setup();
    const { answer, location } = await begin({ scopes: [ZitadelScope.from("orders")] });
    const id = await issuer.token({ aud: issuer.config().clientId, nonce: issuer.nonce });
    issuer.answers.set("/token", () =>
      Response.json({ access_token: "opaque", token_type: "Bearer", id_token: id, expires_in: 60 }),
    );
    const { session } = await auth.login.finish(answer());
    expect(session.tokens.scopes.map(String).join(" ")).toBe(location.searchParams.get("scope"));
  });
});

describe("FinishRefusals", () => {
  it("uses an attempt once", async () => {
    const { auth, begin } = await setup();
    const { answer } = await begin();
    await auth.login.finish(answer());
    await expect(auth.login.finish(answer())).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it.each([
    ["code=c&state=wrong", "callback_invalid"],
    ["error=access_denied&state=STATE", "login_refused"],
    ["state=STATE", "callback_invalid"],
    ["code=c&state=STATE&iss=https://evil.example", "issuer_mismatch"],
  ])("refuses the answer %s", async (query, code) => {
    const { auth, begin, issuer } = await setup();
    const { answer, state } = await begin();
    await expect(auth.login.finish(answer(query.replace("STATE", state)))).rejects.toMatchObject({
      code,
    });
    expect(issuer.requests.some((one) => one.url.pathname === "/token")).toBe(false);
  });

  it("refuses an answer without the attempt cookie", async () => {
    const { auth, begin } = await setup();
    const { state } = await begin();
    const request = new Request(`${callback}?code=c&state=${state}`);
    await expect(auth.login.finish(request)).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it("refuses an expired attempt", async () => {
    const { auth, begin, issuer } = await setup();
    const { answer } = await begin();
    issuer.clock.advance(601);
    await expect(auth.login.finish(answer())).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it("refuses an ID token with another nonce", async () => {
    const { auth, begin, issuer } = await setup();
    const { answer } = await begin();
    issuer.nonce = "other";
    await expect(auth.login.finish(answer())).rejects.toMatchObject({ code: "token_invalid" });
  });

  it("refuses another team than the requested one", async () => {
    const { auth, begin } = await setup();
    const { answer } = await begin({ team: "t1" });
    await expect(auth.login.finish(answer())).rejects.toMatchObject({ code: "login_refused" });
  });

  it("keeps the entry of a refused code for one second only", async () => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(issuer.config(), {
      clock: issuer.clock,
      fetch: async (input, init) =>
        new Request(input, init).url.endsWith("/token")
          ? Response.json({ error: "invalid_grant" }, { status: 400 })
          : issuer.fetch(input, init),
    });
    const put = vi.spyOn(auth.services.cache, "put");
    const redirect = await auth.login.start({});
    const state = new URL(redirect.location).searchParams.get("state");
    const answer = new Request(`${callback}?code=c&state=${state}`, {
      headers: { cookie: cookieOf(redirect.cookies) },
    });
    await expect(auth.login.finish(answer)).rejects.toMatchObject({ code: "server_refused" });
    expect(put).toHaveBeenCalledWith(expect.stringMatching(/^zitadel:attempt:/), "", 1);
  });
});

describe("HookRefuses", () => {
  it("runs the hooks and keeps the cause of a refusal", async () => {
    const cause = new Error("blocked");
    const { auth, begin } = await setup({
      loginHooks: [{ afterLogin: async () => Promise.reject(cause) }],
    });
    const { answer } = await begin();
    await expect(auth.login.finish(answer())).rejects.toMatchObject({
      code: "login_refused",
      cause,
    });
  });

  it("does not let a hook change the user", async () => {
    const hook = {
      afterLogin: async (session: never) =>
        (session as { with(v: object): never }).with({ userId: "x" }),
    };
    const { auth, begin } = await setup({ loginHooks: [hook] });
    const { answer } = await begin();
    await expect(auth.login.finish(answer())).rejects.toMatchObject({ code: "config_invalid" });
  });
});

describe("AssuranceRefused", () => {
  it("refuses a login that is too weak", async () => {
    const { auth, begin } = await setup();
    const { answer } = await begin({ assurance: { mfa: true } });
    await expect(auth.login.finish(answer())).rejects.toMatchObject({ code: "assurance_required" });
  });
});

describe("OwnStepCannotReplaceSecurityValues", () => {
  it("does not let an own step replace a security value", async () => {
    const step = {
      prepare: async (request: { params: URLSearchParams }) => {
        const params = new URLSearchParams(request.params);
        params.set("state", "mine");
        return { ...request, params };
      },
      accept: async (answer: never) => answer,
    };
    const { auth } = await setup({ authorizeSteps: [step] });
    await expect(auth.login.start()).rejects.toMatchObject({ code: "config_invalid" });
  });
});

describe("OwnStepCannotChangeTheRequest", () => {
  it.each([
    ["sets", "scope"],
    ["sets", "request"],
    ["appends", "scope"],
    ["appends", "state"],
  ])("refuses a step that %s %s", async (action, name) => {
    const step = {
      prepare: async (request: { params: URLSearchParams }) => {
        const params = new URLSearchParams(request.params);
        if (action === "sets") {
          params.set(name, "mine");
        } else {
          params.append(name, "mine");
        }
        return { ...request, params };
      },
      accept: async (answer: never) => answer,
    };
    const { auth } = await setup({ authorizeSteps: [step] });
    await expect(auth.login.start()).rejects.toMatchObject({ code: "config_invalid" });
  });
});

describe("AuthorizedParty", () => {
  it.each([
    ["another client", "other", false],
    ["no text", 1, false],
    ["the own client", undefined, true],
  ])("checks an ID token whose azp names %s", async (_name, azp, accepted) => {
    const { auth, issuer, begin } = await setup();
    const token = issuer.token.bind(issuer);
    vi.spyOn(issuer, "token").mockImplementation((claims, header) =>
      token({ ...claims, azp: azp ?? issuer.clientId }, header),
    );
    const { answer } = await begin();
    const finished = auth.login.finish(answer());
    if (accepted) {
      await expect(finished).resolves.toBeDefined();
    } else {
      await expect(finished).rejects.toMatchObject({ code: "token_invalid" });
    }
  });
});

describe("SecondTabStaysValid", () => {
  it("finishes the first login after a second one started", async () => {
    const { auth, issuer, begin } = await setup();
    const first = await begin();
    const second = await auth.login.start(
      {},
      { request: new Request(callback, { headers: { cookie: cookieOf(first.redirect.cookies) } }) },
    );
    issuer.nonce = first.location.searchParams.get("nonce") as string;
    const request = new Request(`${callback}?code=c&state=${first.state}`, {
      headers: { cookie: cookieOf(second.cookies) },
    });
    await expect(auth.login.finish(request)).resolves.toBeDefined();
  });
});

describe("TheSessionKeepsTheResourcesOfTheLogin", () => {
  const resource = ZitadelResourceUrl.from("https://pay.example.com");
  const projects = new Map([[resource, ZitadelProjectId.from("287")]]);

  it("asks for the audience of the project of each resource", async () => {
    const { auth } = await fresh();
    const { location } = await auth.login.start({ resources: [resource], projects });
    expect(new URL(location).searchParams.get("scope")).toContain("project:id:287:aud");
  });

  it("refuses a project of a resource that the login does not ask for", async () => {
    const { auth } = await fresh();
    await expect(auth.login.start({ projects })).rejects.toMatchObject({ code: "config_invalid" });
  });

  it("names every resource in the code exchange", async () => {
    const calendar = ZitadelResourceUrl.from("https://calendar.example.com");
    const { auth, issuer, begin } = await setup();
    const { answer } = await begin({ resources: [resource, calendar], projects });
    await auth.login.finish(answer());
    const exchange = issuer.requests.find((one) => one.url.pathname === "/token");
    expect(exchange?.body.getAll("resource")).toEqual([resource, calendar]);
  });

  it("keeps the resources and their projects in the session", async () => {
    const calendar = ZitadelResourceUrl.from("https://calendar.example.com");
    const { auth, begin } = await setup();
    const { answer } = await begin({ resources: [resource, calendar], projects });
    const { session } = await auth.login.finish(answer());
    expect([...session.requestedResources]).toEqual([
      [resource, "287"],
      [calendar, undefined],
    ]);
  });
});
