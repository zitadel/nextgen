import { ZitadelAuth } from "../src/auth.ts";
import { ZitadelAuthConfig } from "../src/config/config.ts";
import { ZitadelAccessToken, ZitadelSecret } from "../src/credential/credential.ts";
import { wrap } from "../src/guard/guard.ts";
import { ZitadelJwt } from "../src/jose/jose.ts";
import { ZitadelResourceUrl, ZitadelRole, ZitadelTeamId } from "../src/identifier/identifier.ts";
import { ZitadelAction, ZitadelObjectRef } from "../src/permission/permission.ts";
import { ZitadelHostedSession } from "../src/session/sources.ts";
import { fakeSigner, fakeUser, ZitadelFakeUser } from "../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../src/testkit/issuer.ts";

const app = "https://app.example.com";

// The routes of an application with a protected page, and a browser with a jar.
async function serve() {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const routes = auth.routes();
  const orders = wrap(
    auth.guards.login(),
    async (_request, { session }) => new Response(`orders of ${session?.userId}`),
  );
  const jar = new Map<string, string>();
  const send = async (url: string, init: RequestInit = {}) => {
    const headers = new Headers(init.headers);
    if (!headers.has("accept")) {
      headers.set("accept", "text/html");
    }
    headers.set("cookie", [...jar].map(([name, value]) => `${name}=${value}`).join("; "));
    const request = new Request(url, { ...init, headers });
    const { origin, pathname } = new URL(url);
    let response: Response;
    if (origin === issuer.issuer) {
      response = await issuer.fetch(request);
    } else {
      response = pathname === "/orders" ? await orders(request) : await routes(request);
    }
    for (const line of response.headers.getSetCookie()) {
      const [name = "", value = ""] = (line.split(";")[0] as string).split(/=(.*)/);
      if (/max-age=0(;|$)/i.test(line)) {
        jar.delete(name);
      } else {
        jar.set(name, value);
      }
    }
    return response;
  };
  const follow = async (url: string) => {
    let response = await send(url);
    while (response.headers.has("location")) {
      response = await send(new URL(response.headers.get("location") as string, app).href);
    }
    return response;
  };
  const logOut = () =>
    send(`${app}/auth/logout`, {
      method: "POST",
      headers: { "content-type": "application/x-www-form-urlencoded" },
      body: "return_to=%2Fbye",
    });
  return { issuer, auth, send, follow, logOut };
}

const apiOnly = (issuer: ZitadelFakeIssuer) =>
  issuer.config({ redirectUrl: undefined, secrets: undefined, lifetime: undefined });

describe("Configuration", () => {
  it("gives its cache and clock, not its transport", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch });
    expect(auth.cache).toBe(auth.services.cache);
    expect(auth.clock).toBe(auth.services.clock);
    expect("fetch" in auth).toBe(false);
    expect("timeoutMs" in auth).toBe(false);
  });
  it("makes no call when it is built", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    new ZitadelAuth(issuer.config(), { fetch: issuer.fetch });
    expect(issuer.requests).toHaveLength(0);
  });

  it("reads metadata and keys when asked", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    await new ZitadelAuth(issuer.config(), { fetch: issuer.fetch }).ready();
    expect(issuer.requests.map((one) => one.url.pathname)).toEqual([
      "/.well-known/openid-configuration",
      "/keys",
    ]);
  });

  it("refuses a secret and a credential together", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const credential = { authenticate: async (request: never) => request };
    const config = issuer.config({ clientSecret: ZitadelSecret.from("s") });
    expect(() => new ZitadelAuth(config, { credential })).toThrow("config_invalid");
  });

  it.each([
    { issuer: "https://other.example", tokenEndpoint: "https://a/t", keysUrl: "https://a/k" },
    { issuer: "https://issuer.example.com", tokenEndpoint: "https://a/t" },
  ])("refuses the hand written metadata %j", async (serverMetadata) => {
    const issuer = await ZitadelFakeIssuer.create();
    expect(() => new ZitadelAuth(issuer.config(), { serverMetadata })).toThrow("serverMetadata");
  });

  it("refuses a missing issuer", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    expect(() => new ZitadelAuth(issuer.config({ issuer: "" as never }))).toThrow("config_invalid");
  });

  it("refuses a plain http redirect address", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const config = issuer.config({ redirectUrl: "http://app.example.com/cb" });
    expect(() => new ZitadelAuth(config)).toThrow("config_invalid (redirectUrl)");
  });

  it("works as an API without web settings", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(apiOnly(issuer));
    expect(() => auth.logout).toThrow("config_invalid (redirectUrl)");
    await expect(auth.login.start()).rejects.toThrow("config_invalid (redirectUrl)");
    expect(auth.resource("https://a.example" as never)).toBeDefined();
  });

  it("has no sessions without web settings", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(apiOnly(issuer));
    expect(() => auth.sessions).toThrow("config_invalid (redirectUrl)");
    expect(() => auth.middleware()).toThrow("config_invalid (redirectUrl)");
  });

  it("has a default guard without web settings", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(apiOnly(issuer));
    const page = wrap(auth.defaultGuard, async () => new Response());
    expect((await page(new Request(`${app}/orders`))).status).toBe(401);
  });
});

describe("LoginAndLogoutThroughTheRoutes", () => {
  const hosted = (fetch: typeof globalThis.fetch) =>
    new ZitadelHostedSession({
      projectId: "proj-1" as never,
      projectSecret: ZitadelSecret.from("p".repeat(32)),
      fetch,
    });

  it("logs in to reach the protected page", async () => {
    const { follow } = await serve();
    expect(await (await follow(`${app}/orders`)).text()).toBe("orders of user-1");
  });

  it("logs out at the server and revokes the tokens", async () => {
    const { issuer, follow, logOut } = await serve();
    await follow(`${app}/orders`);
    const out = await logOut();
    const location = new URL(out.headers.get("location") as string);
    expect([out.status, location.pathname]).toEqual([303, "/logout"]);
    expect(issuer.revoked.length).toBeGreaterThan(0);
  });

  it("returns from the logout to the named page, logged out", async () => {
    const { send, follow, logOut } = await serve();
    await follow(`${app}/orders`);
    const out = await logOut();
    const location = new URL(out.headers.get("location") as string);
    const state = encodeURIComponent(location.searchParams.get("state") as string);
    const back = await send(`${app}/auth/logout/callback?state=${state}`);
    expect([back.status, back.headers.get("location")]).toEqual([303, "/bye"]);
    expect((await send(`${app}/orders`)).status).toBe(302);
  });

  it("serves the reserved path and has no login route", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const seen: string[] = [];
    const sessionSource = hosted((input) => {
      seen.push(String(input));
      return Promise.resolve(new Response("ok"));
    });
    const routes = new ZitadelAuth(issuer.config(), {
      sessionSource,
      fetch: issuer.fetch,
    }).routes();
    expect((await routes(new Request(`${app}/__nextgen/api/v1/x`))).status).toBe(200);
    expect((await routes(new Request(`${app}/auth/login`))).status).toBe(404);
    expect(seen).toEqual([`${issuer.issuer}/api/v1/x`]);
  });

  it("logs out without a call to the end session endpoint", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const sessionSource = hosted((input, init) => {
      const request = new Request(input, init);
      return Promise.resolve(
        request.url.endsWith("/csrf")
          ? Response.json({ csrf_token: "c" })
          : Response.json({ session_id: "s", project_id: "proj-1", user_id: "u" }),
      );
    });
    const auth = new ZitadelAuth(issuer.config(), { sessionSource, fetch: issuer.fetch });
    const request = new Request(`${app}/auth/logout`, {
      headers: { cookie: "__Host-zitadel_session_proj-1=t" },
    });
    await expect(auth.logout.start(request)).resolves.toMatchObject({ location: "/" });
  });
});

describe("CrossSiteLogoutIsRefused", () => {
  it("answers a cross-site logout with 403", async () => {
    const { send } = await serve();
    const out = await send(`${app}/auth/logout`, {
      method: "POST",
      headers: { "sec-fetch-site": "cross-site" },
    });
    expect(out.status).toBe(403);
  });
});

describe("ProtectedAPI", () => {
  const address = ZitadelResourceUrl.from("https://orders.example.com");

  async function verified() {
    const { issuer, auth } = await serve();
    await auth.ready();
    const user = ZitadelFakeUser.named("ada")
      .inTeam(ZitadelTeamId.from("acme"))
      .withRole(ZitadelRole.from("admin"));
    const token = ZitadelAccessToken.from(await issuer.token(user, { audience: address }));
    const principal = await auth.tokenVerifier.verify(token, auth.resource(address).expectation);
    return { issuer, auth, principal };
  }

  it("verifies a token of the API", async () => {
    const { principal } = await verified();
    expect(principal.id).toBe("ada");
  });

  it("refuses an action that no decider answers", async () => {
    const { auth, principal } = await verified();
    const object = new ZitadelObjectRef("d", "1");
    await expect(
      auth.canAll(principal, ZitadelAction.from("view"), [object]),
    ).rejects.toMatchObject({ code: "config_invalid" });
  });

  it("builds a step up guard", async () => {
    const { auth } = await verified();
    expect(auth.guards.stepUp({ mfa: true })).toBeDefined();
  });
});

// A caller of an application whose decider allows the object "a" only.
async function decided() {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), {
    fetch: issuer.fetch,
    clock: issuer.clock,
    decider: {
      decide: async (questions) => questions.map(({ object }) => ({ allowed: object?.id === "a" })),
    },
  });
  const principal = fakeUser({ clock: issuer.clock }).principal(auth.dialect);
  const view = ZitadelAction.from("view");
  const [a, b] = [new ZitadelObjectRef("doc", "a"), new ZitadelObjectRef("doc", "b")];
  return { auth, principal, view, a, b };
}

describe("CanAnswersABoolean", () => {
  it("answers true or false, and decide gives the whole answer", async () => {
    const { auth, principal, view, a, b } = await decided();
    await expect(auth.can(principal, view, { object: a })).resolves.toBe(true);
    await expect(auth.can(principal, view, { object: b })).resolves.toBe(false);
    await expect(auth.decide(principal, view, { object: b })).resolves.toMatchObject({
      allowed: false,
    });
  });
});

describe("CanAllIsTrueOnlyWhenEveryObjectIsAllowed", () => {
  it("answers false for one refused object, and decideAll keeps the order", async () => {
    const { auth, principal, view, a, b } = await decided();
    await expect(auth.canAll(principal, view, [a])).resolves.toBe(true);
    await expect(auth.canAll(principal, view, [a, b])).resolves.toBe(false);
    await expect(auth.canAll(principal, view, [])).resolves.toBe(true);
    const answers = await auth.decideAll(principal, view, [a, b]);
    expect(answers.map((answer) => answer.allowed)).toEqual([true, false]);
  });
});

// An application of the hosted mode from the environment, with a server that
// signs ada in until the session ends.
function hostedApp() {
  let ended = false;
  const config = ZitadelAuthConfig.fromEnv({
    ZITADEL_URL: "https://id.example.com",
    ZITADEL_PROJECT_ID: "abc",
    ZITADEL_PROJECT_SECRET: "s",
  });
  const auth = new ZitadelAuth(config, {
    fetch: async (input, init) => {
      const request = new Request(input, init);
      if (ended || request.headers.get("cookie") !== "__Host-zitadel_session=tok") {
        return new Response(null, { status: 401 });
      }
      if (request.method === "DELETE") {
        ended = request.headers.get("x-zitadel-csrf") === "c";
        return new Response(null, { status: 204 });
      }
      return request.url.endsWith("/csrf")
        ? Response.json({ csrf_token: "c" })
        : Response.json({ session_id: "s", project_id: "abc", user_id: "ada" });
    },
  });
  const orders = wrap(auth.guards.login(), async (_request, { session }) =>
    Response.json(await auth.me(session)?.profile()),
  );
  const routes = auth.routes();
  const send = (path: string, cookie = "tok", method = "GET") => {
    const request = new Request(`https://app.example.com${path}`, {
      method,
      headers: {
        accept: "text/html",
        cookie: `__Host-zitadel_session_abc=${cookie}`,
        "sec-fetch-site": "same-origin",
      },
    });
    return path === "/orders" ? orders(request) : routes(request);
  };
  return { auth, send };
}

describe("HostedModeFromTheEnvironment", () => {
  it("is ready without a call and protects a page", async () => {
    const { auth, send } = hostedApp();
    await expect(auth.ready()).resolves.toBeUndefined();
    const away = await send("/orders", "other");
    expect(away.headers.get("location")).toBe("/login?next=%2Forders");
    await expect((await send("/orders")).json()).resolves.toHaveProperty("user_id", "ada");
  });
});

describe("HostedModeHasNoOIDCRoutes", () => {
  it.each(["/auth/login", "/auth/callback", "/auth/logout/callback", "/auth/backchannel-logout"])(
    "serves no %s",
    async (path) => {
      expect((await hostedApp().send(path)).status).toBe(404);
    },
  );
});

describe("MeNeedsTheSessionOfTheRequest", () => {
  it("has no reads without one", () => {
    expect(hostedApp().auth.me(undefined)).toBeUndefined();
  });
});

describe("AHostedLogoutEndsTheSessionThroughTheRoute", () => {
  it("ends it at ZITADEL", async () => {
    const { send } = hostedApp();
    const response = await send("/auth/logout", "tok", "POST");
    expect([response.status, response.headers.get("location")]).toEqual([303, "/"]);
    expect(response.headers.getSetCookie()).toHaveLength(1);
    expect((await send("/orders")).status).toBe(302);
  });

  it("refuses a form of another site", async () => {
    const { auth } = hostedApp();
    const response = await auth.routes()(
      new Request("https://app.example.com/auth/logout", {
        method: "POST",
        headers: { origin: "https://evil.example" },
      }),
    );
    expect(response.status).toBe(403);
  });
});

describe("AHostedStepUpRefuses", () => {
  it("answers 401 without a redirect", async () => {
    const { auth } = hostedApp();
    const guarded = wrap(auth.guards.stepUp({ mfa: true }), async () => new Response("in"));
    const response = await guarded(
      new Request("https://app.example.com/a", {
        headers: { cookie: "__Host-zitadel_session_abc=tok" },
      }),
    );
    expect(response.status).toBe(401);
    expect(response.headers.get("location")).toBeNull();
  });
});

describe("AHostedTeamSwitchGoesToTheLoginPage", () => {
  it("names the team", async () => {
    const { auth } = hostedApp();
    const session = await auth.sessions.load(
      new Request("https://app.example.com/a", {
        headers: { cookie: "__Host-zitadel_session_abc=tok" },
      }),
    );
    await expect(
      auth.sessions.switchTeam(session as never, ZitadelTeamId.from("acme")),
    ).rejects.toMatchObject({
      details: { loginUrl: new URL("https://app.example.com/login?next=%2F&team_id=acme") },
    });
  });
});

describe("AChangedKeysAddressIsFollowed", () => {
  it("keeps the old keys until the new address has a usable set", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const address = ZitadelResourceUrl.from("https://orders.example.com");
    const other = await fakeSigner("b");
    const claims = () => {
      const now = Math.floor(issuer.clock.now().getTime() / 1000);
      return {
        iss: issuer.issuer,
        sub: "ada",
        client_id: "c",
        jti: `${now}`,
        aud: [address],
        iat: now,
        exp: now + 300,
      };
    };
    const issued = () => issuer.token(claims(), { typ: "at+jwt" });
    const moved = () =>
      new ZitadelJwt({ clock: issuer.clock }).sign(claims(), other, { typ: "at+jwt" });
    const verify = async (token: Promise<string>) =>
      auth.tokenVerifier.verify(
        ZitadelAccessToken.from(await token),
        auth.resource(address).expectation,
      );
    await expect(verify(issued())).resolves.toBeDefined();

    issuer.answers.set("/.well-known/openid-configuration", () =>
      Response.json({
        issuer: issuer.issuer,
        token_endpoint: `${issuer.issuer}/token`,
        jwks_uri: `${issuer.issuer}/moved`,
      }),
    );
    issuer.answers.set("/moved", () => new Response(null, { status: 500 }));
    issuer.clock.advance(3601);
    await expect(verify(moved())).rejects.toMatchObject({ code: "server_unavailable" });
    await expect(verify(issued())).resolves.toBeDefined();

    issuer.answers.set("/moved", () =>
      Response.json({ keys: [{ ...other.publicKey().jwk, kid: "b" }] }),
    );
    issuer.clock.advance(31);
    await expect(verify(moved())).resolves.toBeDefined();
    await expect(verify(issued())).rejects.toMatchObject({ code: "token_invalid" });
  });
});
