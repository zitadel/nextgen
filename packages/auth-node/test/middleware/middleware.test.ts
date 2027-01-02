import { ZitadelAuth } from "../../src/auth.ts";
import {
  ZitadelAccessToken,
  ZitadelRefreshToken,
  ZitadelSecret,
} from "../../src/credential/credential.ts";
import { claimCaller, wrap } from "../../src/guard/guard.ts";
import { ZitadelV4Dialect, type ZitadelPrincipal } from "../../src/dialect/dialect.ts";
import { ZitadelAllGuards } from "../../src/guard/guards.ts";
import { ZitadelProjectId, ZitadelResourceUrl } from "../../src/identifier/identifier.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { ZitadelRouteHandler } from "../../src/middleware/middleware.ts";
import { fakeUser } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

const app = "https://app.example.com";
const base = `${app}/auth`;

async function setup() {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), {
    fetch: issuer.fetch,
    clock: issuer.clock,
    dialect: new ZitadelV4Dialect(),
  });
  const user = fakeUser({ clock: issuer.clock });
  const cookie = (await auth.sessions.save(user)).map((one) => one.split(";")[0]).join("; ");
  return { issuer, auth, cookie, routes: auth.routes() };
}

describe("RouteConfiguration", () => {
  it("keeps the internal parts out of the public module", async () => {
    const found = Object.keys(await import("../../src/middleware/index.ts"));
    for (const name of ["ZitadelRouteHandler"]) {
      expect(found).not.toContain(name);
    }
  });
  const receiver = { receive: async () => new Response() };

  it.each([
    ["without a handler", { a: undefined }],
    ["at a path that is not below the base", { "/a": receiver }],
    ["at a pattern", { "{x}": receiver }],
  ])("refuses a receiver %s", async (_name, receivers) => {
    const { auth } = await setup();
    expect(
      () =>
        new ZitadelRouteHandler({
          redirectUrl: `${base}/callback`,
          logout: auth.logout,
          receivers: receivers as never,
        }),
    ).toThrow("config_invalid (logoutReceivers)");
  });

  it("starts and finishes a login", async () => {
    const { routes, issuer } = await setup();
    const start = await routes(new Request(`${base}/login?return_to=/orders`));
    expect(start.status).toBe(302);
    const location = new URL(start.headers.get("location") as string);
    issuer.nonce = location.searchParams.get("nonce") as string;
    const cookie = start.headers.getSetCookie()[0]?.split(";")[0] as string;
    const state = location.searchParams.get("state");
    const done = await routes(
      new Request(`${base}/callback?code=c&state=${state}`, { headers: { cookie } }),
    );
    expect(done.status).toBe(303);
    expect(done.headers.get("location")).toBe("/orders");
  });

  it("passes the login hint on", async () => {
    const { routes } = await setup();
    const start = await routes(new Request(`${base}/login?login_hint=a@b.c`));
    const location = new URL(start.headers.get("location") as string);
    expect(location.searchParams.get("login_hint")).toBe("a@b.c");
  });

  it("logs out on POST from its own origin only", async () => {
    const { routes, cookie } = await setup();
    const post = (origin: string) =>
      routes(new Request(`${base}/logout`, { method: "POST", headers: { cookie, origin } }));
    expect((await post("https://evil.example")).status).toBe(403);
    expect((await post(app)).status).toBe(303);
    expect((await routes(new Request(`${base}/logout`, { headers: { cookie } }))).status).toBe(404);
  });

  it("refuses a logout of another site of the same domain", async () => {
    const { routes, cookie } = await setup();
    const out = await routes(
      new Request(`${base}/logout`, {
        method: "POST",
        headers: { cookie, "sec-fetch-site": "same-site" },
      }),
    );
    expect(out.status).toBe(403);
  });

  it("starts a login for the named team", async () => {
    const { routes } = await setup();
    const start = await routes(new Request(`${base}/login?team=t9`));
    expect(start.headers.get("location")).toContain("urn%3Azitadel%3Aiam%3Aorg%3Aid%3At9");
  });

  it("starts a login for the named resource", async () => {
    const { routes } = await setup();
    const start = await routes(new Request(`${base}/login?resource=https%3A%2F%2Fapi.example.com`));
    const location = new URL(start.headers.get("location") as string);
    expect(location.searchParams.getAll("resource")).toEqual(["https://api.example.com"]);
  });

  it("maps a bad resource to 400", async () => {
    const { routes } = await setup();
    expect((await routes(new Request(`${base}/login?resource=nope`))).status).toBe(400);
  });

  it("maps a bad callback to 400", async () => {
    const { routes } = await setup();
    expect((await routes(new Request(`${base}/callback?state=x`))).status).toBe(400);
  });

  it("answers a refused login with 403", async () => {
    const { routes } = await setup();
    const start = await routes(new Request(`${base}/login`));
    const cookie = start.headers.getSetCookie()[0]?.split(";")[0] as string;
    const state = new URL(start.headers.get("location") as string).searchParams.get("state");
    const refused = await routes(
      new Request(`${base}/callback?error=access_denied&state=${state}`, { headers: { cookie } }),
    );
    expect(refused.status).toBe(403);
  });
});

describe("SessionMiddleware", () => {
  it("runs the handler once and lets its errors through", async () => {
    const { auth, cookie } = await setup();
    const next = vi.fn(async () => Promise.reject(new ZitadelAuthError("renewal_refused", {})));
    const request = new Request(`${app}/`, { headers: { cookie } });
    await expect(auth.middleware().handle(request, next)).rejects.toMatchObject({
      code: "renewal_refused",
    });
    expect(next).toHaveBeenCalledOnce();
  });

  it("hands the session to the handler", async () => {
    const { auth, cookie } = await setup();
    const request = new Request(`${app}/`, { headers: { cookie } });
    const response = await auth
      .middleware()
      .handle(request, async (_request, { session }) => new Response(session?.userId));
    expect(await response.text()).toBe("user-1");
  });

  it("hands the caller to the handler", async () => {
    const { auth, cookie } = await setup();
    const request = new Request(`${app}/`, { headers: { cookie } });
    const response = await auth
      .middleware()
      .handle(request, async (_request, { principal }) => new Response(principal?.id));
    expect(await response.text()).toBe("user-1");
  });

  it("names no caller after a refused renewal of an expired token", async () => {
    const { auth, issuer } = await setup();
    issuer.answers.set("/token", () => Response.json({ error: "invalid_grant" }, { status: 400 }));
    const user = fakeUser({
      clock: issuer.clock,
      tokens: {
        accessToken: ZitadelAccessToken.from("fake-access-token"),
        expiresAt: new Date(issuer.clock.now().getTime() - 61_000),
        refreshToken: ZitadelRefreshToken.from("r"),
        scopes: [],
      },
    });
    const cookie = (await auth.sessions.save(user)).map((one) => one.split(";")[0]).join("; ");
    const response = await auth
      .middleware()
      .handle(
        new Request(`${app}/`, { headers: { cookie } }),
        async (_request, { principal, session }) =>
          Response.json({ principal: principal?.id ?? null, session: session?.userId ?? null }),
      );
    expect(await response.json()).toEqual({ principal: null, session: "user-1" });
  });

  it("runs an unsafe request of another site without the session or the user", async () => {
    const { auth, cookie } = await setup();
    const response = await auth.middleware().handle(
      new Request(`${app}/`, {
        method: "POST",
        headers: { cookie, "sec-fetch-site": "cross-site" },
      }),
      async (_request, { principal, session }) =>
        Response.json({ principal: principal?.id ?? null, session: session?.userId ?? null }),
    );
    expect(await response.json()).toEqual({ principal: null, session: null });
  });

  it("passes a request without a session on", async () => {
    const { auth } = await setup();
    const response = await auth
      .middleware()
      .handle(new Request(`${app}/`), async (_request, { session }) =>
        Response.json({ session: session ?? null }),
      );
    expect(await response.json()).toEqual({ session: null });
  });
});

// An application of the hosted mode behind the middleware, whose server answers
// each probe with the status.
function hosted(status: number) {
  const calls: string[] = [];
  const auth = new ZitadelAuth(
    {
      issuer: "https://id.example.com" as never,
      projectId: ZitadelProjectId.from("abc"),
      projectSecret: ZitadelSecret.from("x"),
    },
    {
      fetch: async (input) => {
        calls.push(String(input));
        return Response.json({ session_id: "s", project_id: "abc", user_id: "ada" }, { status });
      },
    },
  );
  const visit = (path: string, cookie: string, guarded = false) => {
    const page = async () => new Response("page");
    const next = guarded ? wrap(auth.guards.login(), page) : page;
    const request = new Request(`https://app.example.com${path}`, {
      headers: { accept: "text/html", cookie: `${cookie}=tok` },
    });
    return auth.middleware().handle(request, (passed) => next(passed));
  };
  return { visit, calls };
}

describe("APublicPageRendersWithoutAVerdict", () => {
  it("keeps the cookie", async () => {
    const response = await hosted(500).visit("/", "__Host-zitadel_session_abc");
    await expect(response.text()).resolves.toBe("page");
    expect(response.headers.getSetCookie()).toEqual([]);
  });
});

describe("AGuardBehindTheMiddlewareAsksOnce", () => {
  it.each([
    [200, 200, 0],
    [401, 302, 1],
    [500, 503, 0],
  ])("answers %i of the server with %i", async (status, want, cookies) => {
    const { visit, calls } = hosted(status);
    const response = await visit("/a", "__Host-zitadel_session_abc", true);
    expect(response.status).toBe(want);
    expect(response.headers.getSetCookie()).toHaveLength(cookies);
    expect(calls).toHaveLength(1);
    if (cookies > 0) {
      expect(response.headers.get("cache-control")).toBe("private, no-store");
    }
  });
});

describe("ACopiedSessionIsNotCached", () => {
  it.each([false, true])("sets the cookie once, guarded: %s", async (guarded) => {
    const response = await hosted(200).visit("/", "__Host-zitadel_session", guarded);
    expect(response.headers.getSetCookie()).toHaveLength(1);
    expect(response.headers.get("cache-control")).toBe("private, no-store");
  });
});

describe("TheProxiedCallsAreNotProbed", () => {
  it.each([
    "/__nextgen/api/v1/x",
    "/.well-known/oauth-authorization-server/__nextgen/oauth/abc",
    "/auth/logout",
  ])("asks nothing for %s", async (path) => {
    const { visit, calls } = hosted(200);
    await visit(path, "__Host-zitadel_session");
    expect(calls).toEqual([]);
  });
});

describe("ASessionMiddlewareOfAnotherInstance", () => {
  it("does not take the caller of this one", async () => {
    const { auth, cookie, issuer } = await setup();
    const secrets = [ZitadelSecret.from("another-secret-".repeat(3))];
    const other = new ZitadelAuth(issuer.config({ secrets }), {
      fetch: issuer.fetch,
      clock: issuer.clock,
    });
    const handler = wrap(auth.guards.login(), async (request) =>
      other
        .middleware()
        .handle(
          request,
          async (_found, { principal, session }) =>
            new Response(`${principal?.id},${session?.userId}`),
        ),
    );

    const response = await handler(new Request(`${app}/orders`, { headers: { cookie } }));

    expect(await response.text()).toBe("undefined,undefined");
  });
});

describe("ATokenDecidesOverTheCookie", () => {
  it("refuses a bad token next to a good cookie and does not run the handler", async () => {
    const { auth, cookie } = await setup();
    const ran: boolean[] = [];
    const handler = wrap(auth.guards.login(), async () => {
      ran.push(true);
      return new Response("ran");
    });
    const request = new Request(`${app}/orders`, {
      headers: { cookie, authorization: "Bearer nonsense" },
    });

    const response = await auth.middleware().handle(request, handler);

    expect(ran).toEqual([]);
    expect(response.status).not.toBe(200);
  });

  it("does not use the cookie of a login guard next to a valid token", async () => {
    const { auth, cookie, issuer } = await setup();
    const token = await issuer.token({ sub: "bob", aud: [issuer.clientId] });
    const ran: boolean[] = [];
    const handler = wrap(auth.guards.login(), async () => {
      ran.push(true);
      return new Response("ran");
    });
    const request = new Request(`${app}/orders`, {
      headers: { cookie, authorization: `Bearer ${token}` },
    });

    await handler(request);

    expect(ran).toEqual([]);
  });
});

describe("ARequestHasOneCaller", () => {
  async function instances() {
    const found = await setup();
    const { issuer } = found;
    const secrets = [ZitadelSecret.from("another-secret-".repeat(3))];
    const other = new ZitadelAuth(issuer.config({ secrets }), {
      fetch: issuer.fetch,
      clock: issuer.clock,
    });
    const saved = await other.sessions.save(fakeUser({ clock: issuer.clock }));
    const otherCookie = saved.map((one) => one.split(";")[0]).join("; ");
    const guardOf = (one: ZitadelAuth) =>
      one.resource(ZitadelResourceUrl.from(app), { audiences: [issuer.clientId as never] }).guard();
    const token = await issuer.token({ sub: "bob", aud: [issuer.clientId] });
    const bearer = `Bearer ${token}`;
    const call = (handler: (request: Request) => Promise<Response>, cookie: string) =>
      handler(new Request(`${app}/orders`, { headers: { cookie, authorization: bearer } }));
    const behind = (one: ZitadelAuth) => async (request: Request) =>
      one
        .middleware()
        .handle(
          request,
          async (_found, { principal, session }) =>
            new Response(`${principal?.id},${session?.userId}`),
        );
    return { ...found, other, otherCookie, guardOf, call, behind };
  }

  async function pinnedTo(one: ZitadelAuth, issuer: ZitadelFakeIssuer, subject: string) {
    const token = ZitadelAccessToken.from(
      await issuer.token({ sub: subject, aud: [issuer.clientId] }),
    );
    return new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      tokenVerifier: {
        verify: (_presented, want, options) => one.tokenVerifier.verify(token, want, options),
      },
    });
  }

  it("refuses two instances that find different callers", async () => {
    const { issuer, auth, cookie, guardOf, call } = await instances();
    const ada = await pinnedTo(auth, issuer, "ada");
    const bob = await pinnedTo(auth, issuer, "bob");
    const inner = wrap(guardOf(bob), async () => new Response("ran"));

    const response = await call(wrap(guardOf(ada), inner), cookie);

    expect(response.status).toBe(403);
  });

  it("hands the handler the token caller next to a session of another user", async () => {
    const { auth, cookie, guardOf, call, behind } = await instances();

    const response = await call(wrap(guardOf(auth), behind(auth)), cookie);

    expect(await response.text()).toBe("bob,undefined");
  });

  it("does not expose the first session to another instance behind all guards", async () => {
    const { auth, cookie, other, call, behind } = await instances();
    const guest = other.guards.signedOut("/home");
    const all = new ZitadelAllGuards(guest, auth.guards.login());

    const response = await call(wrap(all, behind(other)), cookie);

    expect(await response.text()).not.toBe("bob,undefined");
  });

  it("does not run the handler behind the session middleware of another instance", async () => {
    const { auth, cookie, other, guardOf, call } = await instances();
    const resource = wrap(guardOf(other), async () => new Response("ran"));
    const session = wrap(auth.guards.login(), async (request) =>
      other.middleware().handle(request, resource),
    );

    const response = await call(session, cookie);

    expect(await response.text()).not.toBe("ran");
  });
});

describe("ASessionReadKeepsTheCallerAGuardApproved", () => {
  it("hands the handler the approved caller and not a new read of the session", async () => {
    const { auth, cookie } = await setup();
    let first: ZitadelPrincipal | undefined;
    await auth
      .middleware()
      .handle(new Request(`${app}/orders`, { headers: { cookie } }), async (_request, found) => {
        first = found.principal;
        return new Response();
      });
    const request = new Request(`${app}/orders`, { headers: { cookie } });
    expect(claimCaller(request, first, undefined)).toBe(true);

    const response = await auth
      .middleware()
      .handle(
        request,
        async (_request, found) =>
          new Response(found.principal === first ? "approved" : "read again"),
      );

    expect(await response.text()).toBe("approved");
  });
});
