import { readFileSync } from "node:fs";
import { ZitadelProjectId } from "../../src/identifier/identifiers.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelV5Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelAccessToken, ZitadelSealer } from "../../src/credential/credential.ts";
import { ZitadelScope } from "../../src/identifier/identifiers.ts";
import { fakeUser, ZitadelFakeIssuer } from "../../src/testkit/testkit.ts";
import { authorizedFetch, type ZitadelResourceTokenError } from "../../src/token/token.ts";

async function setup() {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const tokenCalls = () => issuer.requests.filter((one) => one.url.pathname === "/token");
  return { issuer, auth, tokenCalls };
}

describe("ZitadelServiceTokenSource", () => {
  it("fetches once and again shortly before expiry", async () => {
    const { issuer, auth, tokenCalls } = await setup();
    const source = auth.tokens.service({ scopes: [ZitadelScope.from("a")] });
    await Promise.all([source.token(), source.token()]);
    await source.token();
    expect(tokenCalls()).toHaveLength(1);
    issuer.clock.advance(271);
    await source.token();
    expect(tokenCalls()).toHaveLength(2);
  });

  it("keeps one source for each set of scopes", async () => {
    const { auth } = await setup();
    expect(auth.tokens.service()).toBe(auth.tokens.service());
  });
});

describe("ZitadelTokens", () => {
  const api = "https://api.example" as never;

  it("adds a token for another API and keeps the rotated refresh token", async () => {
    const { auth, issuer, tokenCalls } = await setup();
    const base = fakeUser({ clock: issuer.clock });
    const session = base.with({
      tokens: { ...base.tokens, refreshToken: { reveal: () => "old" } as never },
      requestedResources: new Map([[api, undefined]]),
    });
    const next = await auth.tokens.accessTokenFor(session, api);
    expect(next.accessTokenFor(api).reveal()).toBeDefined();
    expect(next.tokens.refreshToken?.reveal()).toBe("refresh-1");
    expect(tokenCalls()[0]?.body.get("resource")).toBe("https://api.example");
    await expect(auth.tokens.accessTokenFor(next, api)).resolves.toBe(next);
  });

  const loggedOut = () => fakeUser().with({ requestedResources: new Map([[api, undefined]]) });

  function loggedIn(clock: { now(): Date }, resources: [never, never][]) {
    const base = fakeUser({ clock });
    return base.with({
      tokens: { ...base.tokens, refreshToken: { reveal: () => "old" } as never },
      requestedResources: new Map(resources),
    });
  }

  it("refuses a resource that the login did not ask for", async () => {
    const { auth, issuer, tokenCalls } = await setup();
    const session = loggedIn(issuer.clock, []);
    await expect(auth.tokens.accessTokenFor(session, api)).rejects.toMatchObject({
      code: "config_invalid",
      details: { field: "resource" },
    });
    expect(tokenCalls()).toHaveLength(0);
  });

  // ZITADEL v4 ignores the resource, so the audience names the project.
  it.each([
    ["without the project", "287", "999"],
    ["with another audience only", "287", "https://api.example"],
  ])("refuses a new v4 token %s", async (_name, project, audience) => {
    const { auth, issuer } = await setup();
    const access = await issuer.token({ aud: audience });
    issuer.answers.set("/token", () => Response.json({ access_token: access, expires_in: 60 }));
    const session = loggedIn(issuer.clock, [[api, project as never]]);
    await expect(auth.tokens.accessTokenFor(session, api)).rejects.toMatchObject({
      code: "token_invalid",
    });
  });

  it("accepts a new v4 token with the project", async () => {
    const { auth, issuer } = await setup();
    const access = await issuer.token({ aud: ["287"] });
    issuer.answers.set("/token", () => Response.json({ access_token: access, expires_in: 60 }));
    const session = loggedIn(issuer.clock, [[api, "287" as never]]);
    const next = await auth.tokens.accessTokenFor(session, api);
    expect(next.accessTokenFor(api).reveal()).toBe(access);
  });

  it("refuses a new token without the resource, on other servers", async () => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      dialect: new ZitadelV5Dialect(),
    });
    const access = await issuer.token({ aud: "https://other.example" });
    issuer.answers.set("/token", () => Response.json({ access_token: access, expires_in: 60 }));
    const session = loggedIn(issuer.clock, [[api, undefined as never]]);
    await expect(auth.tokens.accessTokenFor(session, api)).rejects.toMatchObject({
      code: "token_invalid",
    });
  });

  it.each([
    [
      "asks for a login for a resource without its own grant",
      new ZitadelV5Dialect(),
      {
        code: "login_required",
        details: {
          loginUrl: new URL(
            "https://app.example.com/auth/login?resource=https%3A%2F%2Fapi.example",
          ),
        },
      },
    ],
    ["keeps the refusal of the target on ZITADEL v4", undefined, { code: "server_refused" }],
  ])("%s", async (_name, dialect, expected) => {
    const { issuer } = await setup();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      ...(dialect && { dialect }),
    });
    issuer.answers.set("/token", () => Response.json({ error: "invalid_target" }, { status: 400 }));
    const session = loggedIn(issuer.clock, [[api, undefined as never]]);
    await expect(auth.tokens.accessTokenFor(session, api)).rejects.toMatchObject(expected);
  });

  it("needs a refresh token", async () => {
    const { auth } = await setup();
    await expect(auth.tokens.accessTokenFor(loggedOut(), api)).rejects.toMatchObject({
      code: "login_required",
    });
  });

  it("gives the token of a session", async () => {
    const { auth } = await setup();
    const token = await auth.tokens.session(fakeUser()).token();
    expect(token.reveal()).toBe("fake-access-token");
  });
});

describe("authorizedFetch", () => {
  const source = { token: async () => fakeUser().accessToken() };

  it("adds the token and refuses redirects", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>(async () => new Response());
    await authorizedFetch(source, { fetch })("https://api.example/orders");
    const sent = fetch.mock.calls[0]?.[0] as Request;
    expect(sent.headers.get("authorization")).toBe("Bearer fake-access-token");
    expect(sent.redirect).toBe("error");
  });

  it("never sends the token to another origin", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>(async () => new Response());
    const api = authorizedFetch(source, { fetch, origins: ["https://api.example"] });
    await expect(api("https://evil.example/")).rejects.toMatchObject({ code: "config_invalid" });
    expect(fetch).not.toHaveBeenCalled();
  });

  it("applies a proof", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>(async () => new Response());
    const proof = {
      prove: async (request: Request) => {
        request.headers.set("x-proof", "1");
        return request;
      },
    };
    await authorizedFetch(source, { fetch, proof })("https://api.example/");
    const sent = fetch.mock.calls[0]?.[0] as Request;
    expect(sent.headers.get("x-proof")).toBe("1");
  });
});

describe("the cached service token", () => {
  it("has the form and the key that all libraries share", async () => {
    const { auth } = await setup();
    const put = vi.spyOn(auth.services.cache, "put");
    const token = await auth.tokens.service().token();
    const [key, sealed] = put.mock.calls.find(([name]) =>
      name.startsWith("zitadel:token:"),
    ) as unknown as [string, string];
    expect(key).toMatch(/^zitadel:token:[\w-]{43}$/);
    const sealer = new ZitadelSealer(auth.config.secrets ?? []);
    const stored = JSON.parse((await sealer.open("service-token", sealed)) as string) as object;
    expect(stored).toEqual({ Token: token.reveal(), Expires: expect.any(String) });
  });
});

describe("ZitadelTokens sources", () => {
  it("adds the proof of the application to an authorized fetch", async () => {
    const source = {
      token: () => Promise.resolve(ZitadelAccessToken.from("t")),
      proof: {
        prove: (request: Request) => {
          request.headers.set("x-proof", "yes");
          return Promise.resolve(request);
        },
      },
    };
    const seen: (string | null)[] = [];
    const api = authorizedFetch(source, {
      fetch: (input) => {
        seen.push((input as Request).headers.get("x-proof"));
        return Promise.resolve(new Response());
      },
    });
    await api("https://api.example.com/");
    expect(seen).toEqual(["yes"]);
  });
});

describe("the projects of a token source", () => {
  it("asks for the audience of each project", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const bodies: string[] = [];
    const auth = new ZitadelAuth(issuer.config(), {
      clock: issuer.clock,
      fetch: async (input, init) => {
        const request = new Request(input, init);
        if (request.url.endsWith("/token")) {
          bodies.push(await request.clone().text());
        }
        return issuer.fetch(request);
      },
    });
    await auth.tokens.service({ projects: [ZitadelProjectId.from("287")] }).token();
    expect(new URLSearchParams(bodies[0]).get("scope")).toContain("project:id:287:aud");
  });
});

describe("the shared resource vectors", () => {
  const file = JSON.parse(
    readFileSync(new URL("../../../auth-testdata/vectors/resources.json", import.meta.url), "utf8"),
  ) as {
    readonly audience: readonly {
      readonly name: string;
      readonly accepted: boolean;
      readonly aud: readonly string[];
      readonly dialect: "v4" | "v5";
      readonly project?: string;
      readonly resource: string;
    }[];
  };

  it.each(file.audience)("$name", async (one) => {
    const issuer = await ZitadelFakeIssuer.create();
    const v4 = one.dialect === "v4";
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      ...(!v4 && { dialect: new ZitadelV5Dialect() }),
    });
    const access = await issuer.token({ aud: one.aud });
    issuer.answers.set("/token", () =>
      Response.json({ access_token: access, refresh_token: "rotated", expires_in: 60 }),
    );
    const resource = one.resource as never;
    const base = fakeUser({ clock: issuer.clock });
    const session = base.with({
      tokens: { ...base.tokens, refreshToken: { reveal: () => "old" } as never },
      requestedResources: new Map([[resource, one.project as never]]),
    });
    const outcome = await auth.tokens.accessTokenFor(session, resource).then(
      (next) => ({ accepted: true, next }),
      (error: ZitadelResourceTokenError) => ({ accepted: false, next: error.session }),
    );
    expect(outcome.accepted).toBe(one.accepted);
    // The refused token is not kept, the rotated refresh token is.
    expect(outcome.next.resourceTokens.has(resource)).toBe(one.accepted);
    expect(outcome.next.tokens.refreshToken?.reveal()).toBe("rotated");
    expect(outcome.next.accessToken().reveal()).toBe(v4 ? access : "fake-access-token");
  });
});
