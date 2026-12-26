import { ZitadelScope } from "../../src/identifier/identifiers.ts";
import { ZitadelProjectId } from "../../src/identifier/identifiers.ts";
import { ZitadelResourceUrl } from "../../src/identifier/identifiers.ts";
import { readFileSync } from "node:fs";
import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelSealer, ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelAttemptCookie, ZitadelReturnTo } from "../../src/login/login.ts";
import { createServices } from "../../src/port/port.ts";
import type { ZitadelAuthOptions } from "../../src/options.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/testkit.ts";

const callback = "https://app.example.com/auth/callback";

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
    const cookie = redirect.cookies[0]?.split(";")[0] as string;
    const answer = (query = `code=c&state=${state}`) =>
      new Request(`${callback}?${query}`, { headers: { cookie } });
    return { redirect, location, state, answer };
  };
  return { issuer, auth, begin };
}

describe("ZitadelReturnTo", () => {
  it.each(["/orders?a=1#b", "/"])("keeps %s", (value) => {
    expect(ZitadelReturnTo.resolve(value, callback, "/d")).toBe(value);
  });

  it.each([
    undefined,
    "https://evil.example",
    "//evil.example",
    "/\\evil.com",
    "\\\\evil.com",
    "/%5Cevil.com",
    "/a\tb",
    "/a\nb",
    "orders",
  ])("refuses %j", (value) => {
    expect(ZitadelReturnTo.resolve(value, callback, "/d")).toBe("/d");
  });
});

describe("ZitadelLogin", () => {
  it("starts with PKCE, state, nonce and the scopes", async () => {
    const { begin } = await setup();
    const { location, redirect } = await begin({ team: "t1", loginHint: "a@b.c", prompt: "login" });
    const params = location.searchParams;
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

describe("ZitadelAttemptCookie", () => {
  const secret = [ZitadelSecret.from("a".repeat(32))];
  const sealer = new ZitadelSealer(secret);
  const attempts = new ZitadelAttemptCookie(sealer, createServices());
  const attempt = {
    state: "s",
    nonce: "n",
    verifier: "v",
    return_to: "/",
    created_at: Math.floor(Date.now() / 1000),
  };

  it("writes the assurance in the form that all libraries share", async () => {
    const header = await attempts.write([
      { ...attempt, assurance: { mfa: true, maxAgeSeconds: 2, acr: ["x"] } },
    ]);
    const value = header.slice(header.indexOf("=") + 1, header.indexOf(";"));
    expect(JSON.parse((await sealer.open("attempt", value)) as string)).toEqual([
      { ...attempt, assurance: { MFA: true, MaxAge: 2_000_000_000, ACRValues: ["x"] } },
    ]);
  });

  it.each([
    [{ MFA: false, MaxAge: 0, ACRValues: null }, undefined],
    [
      { MFA: true, MaxAge: 3e9, ACRValues: ["x"] },
      { mfa: true, maxAgeSeconds: 3, acr: ["x"] },
    ],
  ])("reads the assurance %o", async (wire, expected) => {
    const value = await sealer.seal("attempt", JSON.stringify([{ ...attempt, assurance: wire }]));
    const request = new Request("https://app.example.com/", {
      headers: { cookie: `__Host-zitadel-attempt=${value}` },
    });
    const [found] = await attempts.read(request);
    expect(found?.assurance).toEqual(expected);
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

describe("the shared return address vectors", () => {
  const file = vectors<{
    origin: string;
    safe: { value: string; path: string }[];
    refused: string[];
  }>("return_to");

  it.each(file.safe)("accepts $value", ({ value, path }) => {
    const result = ZitadelReturnTo.resolve(value, file.origin, "/fallback");
    expect(new URL(result, file.origin).pathname).toBe(path);
  });

  it.each(file.refused)("refuses %j", (value) => {
    expect(ZitadelReturnTo.resolve(value, file.origin, "/fallback")).toBe("/fallback");
  });
});

describe("the projects of a login", () => {
  const resource = ZitadelResourceUrl.from("https://pay.example.com");
  const projects = new Map([[resource, ZitadelProjectId.from("287")]]);

  it("asks for the audience of the project of each resource", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const { location } = await auth.login.start({ resources: [resource], projects });
    expect(new URL(location).searchParams.get("scope")).toContain("project:id:287:aud");
  });

  it("refuses a project of a resource that the login does not ask for", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    await expect(auth.login.start({ projects })).rejects.toMatchObject({ code: "config_invalid" });
  });
});

describe("the asked scopes", () => {
  it("are the scopes of a session whose answer names none", async () => {
    const { auth, issuer, begin } = await setup();
    const { answer, location } = await begin({ scopes: [ZitadelScope.from("orders")] });
    const id = await issuer.token({ aud: issuer.config().clientId, nonce: issuer.nonce });
    issuer.answers.set("/token", () =>
      Response.json({ access_token: "opaque", id_token: id, expires_in: 60 }),
    );
    const { session } = await auth.login.finish(answer());
    expect(session.tokens.scopes.map(String).join(" ")).toBe(location.searchParams.get("scope"));
  });
});
