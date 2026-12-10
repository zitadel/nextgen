/**
 * The server middleware contract: the cases every server SDK runs, written
 * once against {@link ServerSdkAdapter}. Each SDK's middleware test supplies
 * the adapter, the glue between a case and its framework's handler, and calls
 * {@link describeServerMiddleware}.
 */

import type { ZitadelAuthResult, ZitadelMiddlewareOptions } from "@zitadel/sdk-core/middleware";

import { clearJwksCache } from "@zitadel/sdk-core/jwt";
import { clearSessionCheckCache } from "@zitadel/sdk-core/middleware";
import { createSign, generateKeyPairSync } from "node:crypto";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const { privateKey, publicKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
const privateKeyPem = privateKey.export({ type: "pkcs8", format: "pem" }).toString();
const publicKeyJwk = publicKey.export({ format: "jwk" }) as Record<string, unknown>;

function base64url(buf: Buffer): string {
  return buf.toString("base64").replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

let kidCounter = 0;
function nextKid(): string {
  return `server-test-key-${++kidCounter}`;
}

function mockJwks(kid: string): ReturnType<typeof vi.fn> {
  const jwks = { keys: [{ ...publicKeyJwk, kid, alg: "RS256", use: "sig" }] };
  return vi.fn().mockResolvedValue(new Response(JSON.stringify(jwks), { status: 200 }));
}

function makeJwt(
  payload: Record<string, unknown>,
  kid: string,
  typ = "JWT",
  alg = "RS256",
): string {
  const header = base64url(Buffer.from(JSON.stringify({ alg, typ, kid })));
  const body = base64url(Buffer.from(JSON.stringify(payload)));
  const signing = `${header}.${body}`;
  const sig = createSign("SHA256").update(signing).sign(privateKeyPem);
  return `${signing}.${base64url(sig)}`;
}

function ts(offsetSeconds: number): number {
  return Math.floor(Date.now() / 1000) + offsetSeconds;
}

/** The project the app under test signs its users in to. */
const PROJECT = "proj_app";

/**
 * Another project on the same server: a second app, or the console's own
 * project. On one host every port shares the cookie jar, so its session cookie
 * reaches this app too.
 */
const OTHER_PROJECT = "proj_other";

/**
 * The cookie this app keeps its project's session in on a loopback http host
 * (ADR 073, ADR 083).
 */
const SESSION = `zitadel_session_${PROJECT}`;

/** The same cookie over https, where it carries the `__Host-` prefix (ADR 083). */
const SECURE_SESSION = `__Host-zitadel_session_${PROJECT}`;

/**
 * The cookie the server sets on a loopback http host, which every project on
 * that host would share, and where the Console of a local server keeps its
 * session.
 */
const SHARED = "zitadel_session";

/**
 * The server's cookie under its canonical name: where it keeps a session over
 * https, and the name every session goes upstream under (ADR 083).
 */
const SERVER_SESSION = "__Host-zitadel_session";

/** Publishes the test key as the JWKS and returns a signer for tokens it verifies. */
function signer() {
  const kid = nextKid();
  vi.stubGlobal("fetch", mockJwks(kid));
  return (claims: Record<string, unknown> = {}, typ = "JWT", alg = "RS256"): string =>
    makeJwt(
      {
        sub: "user-123",
        email: "user@example.com",
        iss: "http://localhost:4000",
        aud: PROJECT,
        exp: ts(3600),
        ...claims,
      },
      kid,
      typ,
      alg,
    );
}

/** Replaces `fetch` with a stub that records every upstream call. */
function captureFetch(response: () => Response = () => new Response("{}", { status: 200 })) {
  const calls: { url: string; headers: Headers }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation((url: string, init: RequestInit) => {
      calls.push({ url: String(url), headers: new Headers(init?.headers) });
      return Promise.resolve(response());
    }),
  );
  return calls;
}

/** Fails the opaque-session lookup on the network, as a backend that is down does. */
function sessionsMeUnreachable(): void {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      throw new TypeError("fetch failed");
    }),
  );
}

/** Never answers the opaque-session lookup: it ends only when its signal aborts. */
function sessionsMeSilent(): void {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      (_url: string, init?: RequestInit) =>
        new Promise<Response>((_resolve, reject) => {
          init?.signal?.addEventListener("abort", () => reject(init.signal?.reason));
        }),
    ),
  );
}

/**
 * Expects `token` copied into this project's cookie, with the server's
 * attributes, and the shared cookie left as it was: the Console may share the
 * project.
 */
function expectCopied(headers: Headers, token: string): void {
  const setCookies = headers.getSetCookie();
  const copied = setCookies.find((cookie) => cookie.startsWith(`${SESSION}=`));
  expect(setCookies).toHaveLength(1);
  expect(copied).toMatch(new RegExp(`^${SESSION}=${token};`));
  expect(copied).toMatch(/; Path=\/(;|$)/i);
  expect(copied).toMatch(/; Max-Age=[1-9]\d*(;|$)/i);
  expect(copied).not.toMatch(/; Domain=/i);
  expect(copied).toMatch(/; HttpOnly(;|$)/i);
  expect(copied).toMatch(/; SameSite=Lax(;|$)/i);
}

/**
 * Asserts a header clears the session cookie with the attributes it was set with.
 *
 * Name, Path and Domain decide which cookie a clear removes, so a clear without `Path=/` misses
 * the session and leaves it signed in. `HttpOnly` and `SameSite` are checked so the clear matches
 * how the cookie was set.
 *
 * @param cleared - The `Set-Cookie` value that should clear the cookie.
 * @param name - The cookie name it should clear.
 */
function expectCleared(cleared: string | null | undefined, name: string): void {
  expect(cleared).toMatch(new RegExp(`^${name}=;`));
  expect(cleared).toMatch(/Max-Age=0|expires=.*1970/i);
  expect(cleared).toMatch(/; Path=\/(;|$)/i);
  expect(cleared).toMatch(/; HttpOnly(;|$)/i);
  expect(cleared).toMatch(/; SameSite=Lax(;|$)/i);
}

/**
 * Answers the proxy's calls: the proxied sign-out, the session's CSRF token,
 * and a session check with `check`. Records each call's method and the
 * session cookie it sent.
 */
function signOutBackend(
  check: () => Response,
): { method: string; cookie: string | null; csrf: string | null }[] {
  const calls: { method: string; cookie: string | null; csrf: string | null }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const headers = new Headers(init?.headers);
      calls.push({ method, cookie: headers.get("cookie"), csrf: headers.get("x-zitadel-csrf") });
      if (method === "DELETE") {
        return new Response(null, {
          status: 204,
          headers: { "set-cookie": `${SHARED}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax` },
        });
      }
      return new URL(url).pathname === "/api/v1/sessions/me/csrf"
        ? Response.json({ csrf_token: "csrf" })
        : check();
    }),
  );
  return calls;
}

export type ServeOptions = ZitadelMiddlewareOptions;

export interface ServeInit {
  readonly method?: string;
  readonly headers?: Record<string, string>;
  readonly clientIp?: string;
}

export interface Served {
  /** The SDK ended the request itself (proxy, redirect or refusal). */
  readonly answered: boolean;
  readonly status: number;
  readonly headers: Headers;
  /** What a downstream handler reads as the session; undefined when none was set. */
  readonly auth: ZitadelAuthResult | undefined;
  /** The answer's body. */
  readonly body: string;
}

/** What a case needs from a framework: how a request reaches its handler, and how the outcome is read. */
export interface ServerSdkAdapter {
  /** Sends a request to the SDK's handler as the framework would, and reads the outcome. */
  serve(url: string, init?: ServeInit, options?: ServeOptions): Promise<Served>;
  /**
   * Configures the project secret the way the framework's apps do: `configured`
   * in the app's own configuration, `environment` in the environment. Returns
   * the options to add to the handler's.
   */
  configureSecret(configured?: string, environment?: string): ServeOptions;
  /** Configures the project id the same way as {@link configureSecret}. */
  configureProject(configured?: string, environment?: string): ServeOptions;
  /** Reads the auth result the way a page does, from the request context the handler fills. */
  readAuth(context: unknown): Promise<ZitadelAuthResult>;
  /** Asserts, at type level, that the handler is assignable to the framework's handler type. */
  expectHandlerType(): void;
  /**
   * Whether the handler asks the backend about an opaque session cookie on a
   * public route too. Next's middleware leaves that to the page's `getAuth()` and
   * asks only on a protected route; every other SDK asks on every route.
   */
  readonly checksSessionsOnPublicRoutes: boolean;
}

const ORIGIN = "http://localhost:3000";
const OPTIONS: ServeOptions = {
  url: "http://localhost:4000",
  projectId: PROJECT,
  protectedRoutes: ["/admin"],
  loginPath: "/login",
};
const PROXY: ServeOptions = { url: "http://localhost:4000" };

/** Runs the server middleware contract against one SDK's adapter. */
export function describeServerMiddleware(adapter: ServerSdkAdapter): void {
  const { serve, configureSecret, configureProject, readAuth, expectHandlerType } = adapter;
  /** Where the handler asks about an opaque session (see `checksSessionsOnPublicRoutes`). */
  const SESSION_ROUTE = adapter.checksSessionsOnPublicRoutes ? "/" : "/admin";

  /**
   * Answers the opaque-session lookup (`GET /sessions/me`) with `response`. A
   * handler that leaves the session to the page (`checksSessionsOnPublicRoutes`
   * false, Next's `getAuth()`) may see the page ask too, so each lookup gets a
   * copy; every other handler reads the answer once, and a second lookup in one
   * request fails.
   */
  function sessionsMe(response: Response): void {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => (adapter.checksSessionsOnPublicRoutes ? response : response.clone())),
    );
  }

  // The JWKS cache is module-level and per issuer: start every case from a cold
  // cache, so each one fetches the keys its own mock publishes. So is the memo of
  // sessions the backend placed in another project, which each case answers anew.
  beforeEach(() => {
    clearJwksCache();
    clearSessionCheckCache();
  });

  describe("server middleware", () => {
    /** The proxy of an app that knows its project. */
    const APP_PROXY: ServeOptions = { ...PROXY, projectId: PROJECT };

    beforeEach(() => {
      vi.restoreAllMocks();
    });

    afterEach(() => {
      vi.unstubAllGlobals();
      vi.unstubAllEnvs();
    });

    it("public route with no token continues as unauthenticated", async () => {
      const served = await serve(`${ORIGIN}/`, {}, OPTIONS);

      expect(served.answered).toBe(false);
      expect(served.auth?.isAuthenticated).toBe(false);
    });

    it("protected route with no token redirects to /login?next=/admin", async () => {
      const served = await serve(`${ORIGIN}/admin`, {}, OPTIONS);

      expect(served.status).toBe(302);
      expect(served.headers.get("location")).toContain("/login");
      expect(served.headers.get("location")).toContain("next=%2Fadmin");
    });

    it("protected route with a query string redirects to /login?next=/admin?tab=x", async () => {
      const served = await serve(`${ORIGIN}/admin?tab=x`, {}, OPTIONS);

      expect(served.status).toBe(302);
      const location = new URL(served.headers.get("location") ?? "", ORIGIN);
      expect(`${location.pathname}${location.search}`).toBe("/login?next=%2Fadmin%3Ftab%3Dx");
    });

    it("does not nest a next parameter the request already carries", async () => {
      const served = await serve(`${ORIGIN}/admin?tab=x&next=%2Fbilling`, {}, OPTIONS);

      expect(served.status).toBe(302);
      const location = new URL(served.headers.get("location") ?? "", ORIGIN);
      expect(location.searchParams.getAll("next")).toEqual(["/admin?tab=x"]);
    });

    // Routers that canonicalise to a trailing slash request `/profile/`, which
    // must not slip past `protectedRoutes: ["/profile"]`.
    it("protected route requested with a trailing slash redirects to login", async () => {
      const served = await serve(
        `${ORIGIN}/profile/`,
        {},
        { ...OPTIONS, protectedRoutes: ["/profile"] },
      );

      expect(served.status).toBe(302);
      expect(served.headers.get("location")).toContain("/login");
    });

    it("protected route with a valid cookie token authenticates", async () => {
      const sign = signer();
      const token = sign();

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${token}` } },
        OPTIONS,
      );

      expect(served.answered).toBe(false);
      expect(served.auth).toMatchObject({ isAuthenticated: true, session: { token } });
    });

    it("protected route with a valid Bearer token authenticates", async () => {
      const sign = signer();
      const token = sign();

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { authorization: `Bearer ${token}` } },
        OPTIONS,
      );

      expect(served.answered).toBe(false);
      expect(served.auth).toMatchObject({ isAuthenticated: true, session: { token } });
    });

    it("Bearer token takes precedence over the session cookie", async () => {
      const sign = signer();
      const bearer = sign({ sub: "bearer-user" });
      const cookie = sign({ sub: "cookie-user" });

      const served = await serve(
        `${ORIGIN}/`,
        { headers: { authorization: `Bearer ${bearer}`, cookie: `${SESSION}=${cookie}` } },
        OPTIONS,
      );

      expect(served.auth).toMatchObject({ isAuthenticated: true, session: { token: bearer } });
    });

    it("token with no sub claim is redirected to login on a protected route", async () => {
      const sign = signer();
      const token = sign({ sub: undefined });

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${token}` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expect(new URL(served.headers.get("location") ?? "", ORIGIN).pathname).toBe("/login");
    });

    it("token with no sub claim continues as unauthenticated on a public route", async () => {
      const sign = signer();
      const token = sign({ sub: undefined });

      const served = await serve(
        `${ORIGIN}/`,
        { headers: { cookie: `${SESSION}=${token}` } },
        OPTIONS,
      );

      expect(served.answered).toBe(false);
      expect(served.auth?.isAuthenticated).toBe(false);
    });

    it("token with a disallowed typ is rejected", async () => {
      const sign = signer();
      const token = sign({}, "refresh_token");

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${token}` } },
        { ...OPTIONS, allowedTokenTypes: ["JWT", "at+JWT"] },
      );

      expect(served.status).toBe(302);
    });

    it("token with a disallowed algorithm is rejected", async () => {
      const sign = signer();
      const token = sign();

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${token}` } },
        { ...OPTIONS, allowedAlgorithms: ["ES256"] },
      );

      expect(served.status).toBe(302);
    });

    it('token with alg "none" is rejected without fetching JWKS', async () => {
      const sign = signer();
      const token = sign({}, "JWT", "none");

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${token}` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expect(vi.mocked(fetch)).not.toHaveBeenCalled();
    });

    it("RS256 tokens are accepted by default", async () => {
      const sign = signer();
      const token = sign();

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${token}` } },
        OPTIONS,
      );

      expect(served.answered).toBe(false);
      expect(served.auth?.isAuthenticated).toBe(true);
    });

    it("redirect preserves existing query params in loginPath", async () => {
      const served = await serve(
        `${ORIGIN}/admin`,
        {},
        { ...OPTIONS, loginPath: "/login?tab=sso" },
      );

      expect(served.status).toBe(302);
      const parsed = new URL(served.headers.get("location") ?? "", ORIGIN);
      expect(parsed.searchParams.get("tab")).toBe("sso");
      expect(parsed.searchParams.get("next")).toBe("/admin");
    });

    it("invalid token clears the stale session cookie and redirects", async () => {
      const sign = signer();
      const parts = sign().split(".");
      const tampered = `${parts[0]}.${parts[1]}.invalidsig`;

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${tampered}` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expectCleared(served.headers.get("set-cookie"), SESSION);
    });

    it("accepts a relative loginPath and redirects correctly", async () => {
      const served = await serve(`${ORIGIN}/admin`, {}, { ...OPTIONS, loginPath: "/custom-login" });

      expect(served.status).toBe(302);
      expect(served.headers.get("location")).toContain("/custom-login");
    });

    it("absolute loginPath throws", async () => {
      await expect(
        serve(`${ORIGIN}/admin`, {}, { ...OPTIONS, loginPath: "https://evil.example.com/phish" }),
      ).rejects.toThrow(/loginPath must be a relative path/i);
    });

    it("protocol-relative loginPath throws", async () => {
      await expect(
        serve(`${ORIGIN}/admin`, {}, { ...OPTIONS, loginPath: "//evil.example.com/phish" }),
      ).rejects.toThrow(/loginPath must be a relative path/i);
    });

    it("refuses a request that carries the auth header on the proxy path", async () => {
      const calls = captureFetch();

      const served = await serve(
        `${ORIGIN}/__nextgen/v1/flows`,
        { headers: { "x-zitadel-auth-token": "forged" } },
        PROXY,
      );

      expect(served.status).toBe(400);
      expect(calls).toHaveLength(0);
    });

    // The name from before the rename is no credential and no source of one.
    it("grants no session to the old x-nextgen-auth-token header", async () => {
      const calls = captureFetch();

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { "x-nextgen-auth-token": "forged" } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expect(served.headers.get("location")).toContain("/login");
      expect(calls).toHaveLength(0);
    });

    it("forwards upstream Set-Cookie headers", async () => {
      const upstream = new Headers();
      upstream.append("set-cookie", `${SHARED}=abc; HttpOnly; SameSite=Lax`);
      captureFetch(() => new Response("{}", { status: 200, headers: upstream }));

      const served = await serve(`${ORIGIN}/__nextgen/v1/flows`, {}, PROXY);

      expect(served.headers.get("set-cookie")).toBe(`${SHARED}=abc; HttpOnly; SameSite=Lax`);
    });

    it("passes cookies through to the backend when no project is configured", async () => {
      const calls = captureFetch();

      await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/me`,
        { headers: { cookie: `${SHARED}=tok; theme=dark` } },
        { ...PROXY, ...configureProject(undefined, undefined) },
      );

      expect(calls[0]?.headers.get("cookie")).toBe(`${SHARED}=tok; theme=dark`);
    });

    it("names a proxied session cookie for this app's project", async () => {
      const upstream = new Headers();
      upstream.append("set-cookie", `${SHARED}=abc; Path=/; HttpOnly; SameSite=Lax`);
      captureFetch(() => new Response("{}", { status: 200, headers: upstream }));

      const served = await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/exchange`,
        { method: "POST" },
        APP_PROXY,
      );

      expect(served.headers.get("set-cookie")).toBe(
        `${SESSION}=abc; Path=/; HttpOnly; SameSite=Lax`,
      );
    });

    it("names a proxied session cookie for this app's project over https", async () => {
      const upstream = new Headers();
      upstream.append(
        "set-cookie",
        `${SERVER_SESSION}=abc; Path=/; Max-Age=60; HttpOnly; Secure; SameSite=Lax`,
      );
      captureFetch(() => new Response("{}", { status: 200, headers: upstream }));

      const served = await serve(
        "https://app.example.com/__nextgen/sessions/exchange",
        { method: "POST" },
        APP_PROXY,
      );

      expect(served.headers.get("set-cookie")).toBe(
        `${SECURE_SESSION}=abc; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure`,
      );
    });

    it("sends this project's session cookie upstream under the server's name", async () => {
      const calls = captureFetch();

      await serve(
        `${ORIGIN}/__nextgen/users/me`,
        { headers: { cookie: `theme=dark; ${SESSION}=mine` } },
        APP_PROXY,
      );

      expect(calls[0]?.headers.get("cookie")).toBe(`theme=dark; ${SERVER_SESSION}=mine`);
    });

    // The shared cookie may hold the Console's session, and another app's cookie
    // holds that app's: neither is this app's to use.
    it("keeps other projects' session cookies from the backend", async () => {
      const calls = captureFetch();

      await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/me`,
        {
          method: "DELETE",
          headers: {
            cookie: [
              `${SHARED}=console`,
              `${SERVER_SESSION}=console`,
              `zitadel_session_${OTHER_PROJECT}=other`,
              `__Host-zitadel_session_${OTHER_PROJECT}=other`,
              "_zflow=f",
            ].join("; "),
          },
        },
        APP_PROXY,
      );

      expect(calls[0]?.headers.get("cookie")).toBe("_zflow=f");
      expect(calls.map((call) => call.headers.get("cookie") ?? "").join("; ")).not.toContain(
        "other",
      );
    });

    // A session kept under the shared name before ADR 073 reaches the backend
    // only where the backend holds it to this project.
    it("sends the shared session cookie only to this project's session probe", async () => {
      const calls = captureFetch();
      const headers = { cookie: `${SHARED}=old` };

      await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/me?project_id=${PROJECT}`,
        { headers },
        APP_PROXY,
      );
      await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/me`,
        { method: "DELETE", headers },
        APP_PROXY,
      );

      // The sign-out goes up without it; the proxy then asks this project's
      // probe about it, to retire it.
      const probe = `${PROXY.url}/api/v1/sessions/me?project_id=${PROJECT}`;
      expect(calls.map((call) => [call.url, call.headers.get("cookie")])).toEqual([
        [probe, `${SERVER_SESSION}=old`],
        [`${PROXY.url}/api/v1/sessions/me`, null],
        [probe, `${SERVER_SESSION}=old`],
      ]);
    });

    it("copies this project's session out of the shared cookie on the session probe", async () => {
      const answer = {
        project_id: PROJECT,
        user_id: "u1",
        expires_at: new Date(Date.now() + 3_600_000).toISOString(),
      };
      captureFetch(() => Response.json(answer));

      const served = await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/me?project_id=${PROJECT}`,
        { headers: { cookie: `${SHARED}=old` } },
        APP_PROXY,
      );

      expect(JSON.parse(served.body)).toEqual(answer);
      expectCopied(served.headers, "old");
    });

    // Left in place, a session of this project kept under the shared name would
    // sign its user back in once the app's own cookie is gone.
    it("ends and clears a session of this project kept under the shared name on sign-out", async () => {
      const calls = signOutBackend(() =>
        Response.json({ project_id: PROJECT, user_id: "earlier" }),
      );

      const served = await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/me`,
        {
          method: "DELETE",
          headers: {
            "x-zitadel-csrf": "from-browser",
            cookie: `${SESSION}=current; ${SHARED}=earlier`,
          },
        },
        APP_PROXY,
      );

      const setCookies = served.headers.getSetCookie();
      expect(setCookies.some((cookie) => new RegExp(`^${SESSION}=;`).test(cookie))).toBe(true);
      expect(setCookies.some((cookie) => new RegExp(`^${SHARED}=;`).test(cookie))).toBe(true);
      expect(calls).toEqual([
        { method: "DELETE", cookie: `${SERVER_SESSION}=current`, csrf: "from-browser" },
        { method: "GET", cookie: `${SERVER_SESSION}=earlier`, csrf: null },
        { method: "GET", cookie: `${SERVER_SESSION}=earlier`, csrf: null },
        { method: "DELETE", cookie: `${SERVER_SESSION}=earlier`, csrf: "csrf" },
      ]);
    });

    it("leaves the Console's session of another project under the shared name on sign-out", async () => {
      const calls = signOutBackend(() =>
        Response.json({ code: "sess.project_mismatch" }, { status: 403 }),
      );

      const served = await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/me`,
        {
          method: "DELETE",
          headers: {
            "x-zitadel-csrf": "from-browser",
            cookie: `${SESSION}=current; ${SHARED}=console`,
          },
        },
        APP_PROXY,
      );

      expect(served.headers.getSetCookie().some((cookie) => cookie.startsWith(`${SHARED}=`))).toBe(
        false,
      );
      expect(calls).toEqual([
        { method: "DELETE", cookie: `${SERVER_SESSION}=current`, csrf: "from-browser" },
        { method: "GET", cookie: `${SERVER_SESSION}=console`, csrf: null },
      ]);
    });

    it("ends this app's session over https on sign-out", async () => {
      const calls = signOutBackend(() => Response.json({ project_id: PROJECT, user_id: "u1" }));

      const served = await serve(
        "https://app.example.com/__nextgen/sessions/me",
        {
          method: "DELETE",
          headers: { "x-zitadel-csrf": "from-browser", cookie: `${SECURE_SESSION}=current` },
        },
        APP_PROXY,
      );

      expect(served.headers.getSetCookie()).toEqual([
        `${SECURE_SESSION}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure`,
      ]);
      expect(calls).toEqual([
        { method: "DELETE", cookie: `${SERVER_SESSION}=current`, csrf: "from-browser" },
      ]);
    });

    // The IdP callback answers 303 back to the page sign-in started on: a
    // top-level navigation, so a dropped Location strands the browser.
    it.each([
      ["/profile?signed=1", "http://localhost:3000/profile?signed=1"],
      ["http://localhost:3000/profile", "http://localhost:3000/profile"],
      ["http://internal:4000/profile", "http://localhost:3000/profile"],
      ["//evil.example/x", "http://localhost:3000/x"],
      ["/\\evil.example/x", "http://localhost:3000/x"],
    ])("forwards an upstream Location %s onto this app as %s", async (location, expected) => {
      captureFetch(() => new Response(null, { status: 303, headers: { location } }));

      const served = await serve(`${ORIGIN}/__nextgen/idp/callback?code=x`, {}, PROXY);

      expect(served.headers.get("location")).toBe(expected);
    });

    it("keeps a caller-supplied credential on the handoff exchange", async () => {
      const calls = captureFetch();

      await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/exchange`,
        { method: "POST", headers: { authorization: "Bearer pk-caller" } },
        { ...PROXY, ...configureSecret("sk-1") },
      );

      expect(calls[0]?.headers.get("authorization")).toBe("Bearer pk-caller");
    });

    it("appends the client IP to an existing X-Forwarded-For chain", async () => {
      const calls = captureFetch();

      await serve(
        `${ORIGIN}/__nextgen/v1/flows`,
        { headers: { "x-forwarded-for": "10.0.0.1" }, clientIp: "10.0.0.2" },
        PROXY,
      );

      expect(calls[0]?.headers.get("x-forwarded-for")).toBe("10.0.0.1, 10.0.0.2");
    });

    it("sets X-Forwarded-For from the client IP when no chain exists", async () => {
      const calls = captureFetch();

      await serve(`${ORIGIN}/__nextgen/v1/flows`, { clientIp: "10.0.0.2" }, PROXY);

      expect(calls[0]?.headers.get("x-forwarded-for")).toBe("10.0.0.2");
    });

    it("omits X-Forwarded-For when no client IP is available", async () => {
      const calls = captureFetch();

      await serve(`${ORIGIN}/__nextgen/v1/flows`, { headers: { "x-real-ip": "10.9.9.9" } }, PROXY);

      expect(calls[0]?.headers.has("x-forwarded-for")).toBe(false);
    });

    it("ignores a client-supplied x-real-ip when the runtime provides an address", async () => {
      const calls = captureFetch();

      await serve(
        `${ORIGIN}/__nextgen/v1/flows`,
        { headers: { "x-real-ip": "10.9.9.9" }, clientIp: "10.0.0.2" },
        PROXY,
      );

      expect(calls[0]?.headers.get("x-forwarded-for")).toBe("10.0.0.2");
    });

    it("ignores a client-supplied x-real-ip when an X-Forwarded-For chain exists", async () => {
      const calls = captureFetch();

      await serve(
        `${ORIGIN}/__nextgen/v1/flows`,
        {
          headers: { "x-forwarded-for": "10.0.0.1", "x-real-ip": "10.9.9.9" },
          clientIp: "10.0.0.2",
        },
        PROXY,
      );

      expect(calls[0]?.headers.get("x-forwarded-for")).toBe("10.0.0.1, 10.0.0.2");
    });

    it("does not proxy a path that only shares the prefix without a separator", async () => {
      const calls = captureFetch();

      const served = await serve(`${ORIGIN}/__nextgen-evil/resource`, {}, PROXY);

      expect(calls).toHaveLength(0);
      expect(served.answered).toBe(false);
    });

    // The control for the case below: the same route, not ignored, is protected. Without it a
    // middleware that does nothing would pass the ignored case too.
    it("redirects the same route to login when it is not ignored", async () => {
      const served = await serve(
        `${ORIGIN}/health`,
        {},
        { ...OPTIONS, protectedRoutes: ["/health"] },
      );

      expect(served.status).toBe(302);
    });

    it("skips auth handling on an ignored route", async () => {
      const served = await serve(
        `${ORIGIN}/health`,
        {},
        { ...OPTIONS, protectedRoutes: ["/health"], ignoredRoutes: ["/health"] },
      );

      expect(served.answered).toBe(false);
      expect(served.status).toBe(200);
      expect(served.auth?.isAuthenticated ?? false).toBe(false);
    });

    it("hands the auth result to the next handler when the request continues", async () => {
      const sign = signer();
      const token = sign();

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${token}` } },
        OPTIONS,
      );

      expect(served.answered).toBe(false);
      expect(served.status).toBe(200);
      expect(served.auth).toMatchObject({ isAuthenticated: true, session: { token } });
    });

    // A handler run where the middleware did not run has no session to read.
    it.each([[undefined], [{}]])(
      "reads a missing session from %j as signed out",
      async (context) => {
        expect(await readAuth(context)).toEqual({ isAuthenticated: false, session: null });
      },
    );

    it("returns the redirect without continuing on a protected route miss", async () => {
      const served = await serve(`${ORIGIN}/admin`, {}, OPTIONS);

      expect(served.answered).toBe(true);
      expect(served.status).toBe(302);
      expect(served.headers.get("location")).toContain("/login");
    });

    // Checked by `tsc -p tsconfig.spec.json`.
    it("is assignable to the framework's request handler type", () => {
      expectHandlerType();
    });

    it("signs in a live session that names a user", async () => {
      sessionsMe(
        Response.json({
          project_id: PROJECT,
          user_id: "u1",
          user: { identifier: "ada@example.com", identifier_property: "email", display: "Ada" },
        }),
      );

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.answered).toBe(false);
      expect(served.auth).toMatchObject({
        isAuthenticated: true,
        session: { token: "opaque-session-token" },
      });
    });

    // CreateSession sets the cookie before any factor is verified: an abandoned
    // sign-in must not open protected routes.
    it("redirects an anonymous session on a protected route to login", async () => {
      sessionsMe(Response.json({ project_id: PROJECT }));

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expect(new URL(served.headers.get("location") ?? "", ORIGIN).pathname).toBe("/login");
    });

    it("keeps an anonymous session's cookie, since its sign-in may still complete", async () => {
      sessionsMe(Response.json({ project_id: PROJECT }));

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.headers.get("set-cookie")).toBeNull();
    });

    it("treats a 200 session without a user as anonymous on a public route", async () => {
      sessionsMe(Response.json({ project_id: PROJECT }));

      const served = await serve(
        `${ORIGIN}/`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.answered).toBe(false);
      expect(served.auth?.isAuthenticated ?? false).toBe(false);
      expect(served.headers.get("set-cookie")).toBeNull();
    });

    it("redirects a session whose answer has a null user id to login on a protected route", async () => {
      sessionsMe(Response.json({ project_id: PROJECT, user_id: null }));

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expect(new URL(served.headers.get("location") ?? "", ORIGIN).pathname).toBe("/login");
    });

    // A handler that leaves an opaque session to the page off a protected route
    // keeps the cookie until a protected route finds it dead and clears it.
    it("reads a dead session cookie as signed out on a public page", async () => {
      sessionsMe(new Response(null, { status: 401 }));

      const served = await serve(
        `${ORIGIN}/`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.auth).toEqual({ isAuthenticated: false, session: null });
      if (adapter.checksSessionsOnPublicRoutes) {
        expectCleared(served.headers.get("set-cookie"), SESSION);
      } else {
        expect(served.headers.get("set-cookie")).toBeNull();
      }
    });

    it("clears a dead session cookie and redirects on a protected route", async () => {
      sessionsMe(new Response(null, { status: 401 }));

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expectCleared(served.headers.get("set-cookie"), SESSION);
    });

    it("clears the cookie of a session that is gone", async () => {
      sessionsMe(
        Response.json(
          { code: "sess.not_found", message: "The session was not found" },
          { status: 404 },
        ),
      );

      const served = await serve(
        `${ORIGIN}${SESSION_ROUTE}`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        OPTIONS,
      );

      expectCleared(served.headers.get("set-cookie"), SESSION);
    });

    // The backend answers 500, never 401, when it cannot decide whether a session
    // is live (its token or key store failed), so that an outage does not sign
    // every user out. Only its refusal makes a cookie dead.
    describe.each([
      ["a 500", () => sessionsMe(new Response(null, { status: 500 }))],
      ["a 502", () => sessionsMe(new Response("Bad gateway", { status: 502 }))],
      ["a 200 with an empty body", () => sessionsMe(new Response(null, { status: 200 }))],
      [
        "a 200 that is not JSON",
        () =>
          sessionsMe(
            new Response("<html>Bad gateway</html>", {
              status: 200,
              headers: { "content-type": "text/html" },
            }),
          ),
      ],
      ["no answer in time", sessionsMeSilent],
      ["a network error", sessionsMeUnreachable],
    ])("when the session check gets %s", (_label, backend) => {
      // Short, so that a backend that never answers times out quickly.
      const options: ServeOptions = { ...OPTIONS, opaqueTokenTimeoutMs: 10 };

      beforeEach(() => {
        vi.spyOn(console, "warn").mockImplementation(() => {});
        backend();
      });

      it("keeps the session cookie and renders a public page signed out", async () => {
        const served = await serve(
          `${ORIGIN}/`,
          { headers: { cookie: `${SESSION}=opaque-session-token` } },
          options,
        );

        expect(served.answered).toBe(false);
        expect(served.auth).toEqual({ isAuthenticated: false, session: null });
        expect(served.headers.get("set-cookie")).toBeNull();
      });

      it("answers 503 on a protected route and keeps the session cookie", async () => {
        const served = await serve(
          `${ORIGIN}/admin`,
          { headers: { cookie: `${SESSION}=opaque-session-token` } },
          options,
        );

        expect(served.answered).toBe(true);
        expect(served.status).toBe(503);
        expect(served.headers.get("set-cookie")).toBeNull();
      });
    });

    it("does not sign in a live session of another project", async () => {
      sessionsMe(Response.json({ project_id: OTHER_PROJECT, user_id: "u1" }));

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SHARED}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expect(served.headers.get("location")).toContain("/login");
    });

    it("reads a live session of another project as signed out on a public page", async () => {
      sessionsMe(Response.json({ project_id: OTHER_PROJECT, user_id: "u1" }));

      const served = await serve(
        `${ORIGIN}/`,
        { headers: { cookie: `${SHARED}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.answered).toBe(false);
      expect(served.auth?.isAuthenticated).toBe(false);
    });

    // That session is live in its own project: clearing the cookie would sign the
    // person out of the app it belongs to.
    it("keeps the cookie of another project's session", async () => {
      sessionsMe(Response.json({ project_id: OTHER_PROJECT, user_id: "u1" }));

      const served = await serve(
        `${ORIGIN}/`,
        { headers: { cookie: `${SHARED}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.headers.get("set-cookie")).toBeNull();
    });

    it("reads the session from this project's cookie before the shared one", async () => {
      const calls = captureFetch(() => Response.json({ project_id: PROJECT, user_id: "u1" }));

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SHARED}=console; ${SESSION}=mine` } },
        OPTIONS,
      );

      expect(served.auth).toMatchObject({ isAuthenticated: true, session: { token: "mine" } });
      expect(calls[0]?.headers.get("cookie")).toBe(`${SERVER_SESSION}=mine`);
      expect(served.headers.get("set-cookie")).toBeNull();
    });

    it("ignores the session cookie of another project's app", async () => {
      const calls = captureFetch();

      const served = await serve(
        `${ORIGIN}/`,
        { headers: { cookie: `zitadel_session_${OTHER_PROJECT}=other` } },
        OPTIONS,
      );

      expect(served.auth?.isAuthenticated).toBe(false);
      expect(calls).toHaveLength(0);
      expect(served.headers.get("set-cookie")).toBeNull();
    });

    // The name from before the project-named cookie is no credential and no source of one.
    it("reads no session from the old __nextgen_session cookies", async () => {
      const calls = captureFetch();

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `__nextgen_session=old; __nextgen_session_${PROJECT}=old` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expect(calls).toHaveLength(0);
      expect(served.headers.getSetCookie()).toEqual([]);
    });

    // Any sibling host can plant an unprefixed cookie, and an https app never
    // sets one.
    it("reads no unprefixed session cookie over https", async () => {
      const calls = captureFetch();

      const served = await serve(
        "https://app.example.com/admin",
        { headers: { cookie: `${SESSION}=planted; ${SHARED}=planted` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expect(calls).toHaveLength(0);
    });

    // A session this app's users signed in to before ADR 073 sits under the
    // shared name; it moves the first time the app reads it.
    it("copies this project's session out of the shared cookie", async () => {
      sessionsMe(
        Response.json({
          project_id: PROJECT,
          user_id: "u1",
          expires_at: new Date(Date.now() + 3_600_000).toISOString(),
        }),
      );

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SHARED}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.auth).toMatchObject({
        isAuthenticated: true,
        session: { token: "opaque-session-token" },
      });
      expectCopied(served.headers, "opaque-session-token");
    });

    // A shared cache must hand neither the cookie nor the session token in it to
    // the next visitor.
    it("keeps a page that sets a session cookie out of shared caches", async () => {
      sessionsMe(Response.json({ project_id: PROJECT, user_id: "u1" }));

      const served = await serve(
        `${ORIGIN}${SESSION_ROUTE}`,
        { headers: { cookie: `${SHARED}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.headers.getSetCookie()).toHaveLength(1);
      expect(served.headers.get("cache-control")).toBe("private, no-store");
    });

    it("copies with Secure behind a TLS proxy that talks to the app over loopback", async () => {
      sessionsMe(Response.json({ project_id: PROJECT, user_id: "u1" }));

      const served = await serve(
        `http://127.0.0.1:3000${SESSION_ROUTE}`,
        {
          headers: {
            cookie: `${SERVER_SESSION}=opaque-session-token`,
            "x-forwarded-proto": "https",
            "x-forwarded-host": "app.example.com",
          },
        },
        OPTIONS,
      );

      expect(served.headers.getSetCookie()[0]).toMatch(/; Secure(;|$)/i);
    });

    // Safari drops a Secure cookie over plain http, and it would keep sending
    // the dead one.
    it("clears a dead session cookie without Secure over plain http to a loopback address", async () => {
      sessionsMe(new Response(null, { status: 401 }));

      const served = await serve(
        `http://127.0.0.1:3000${SESSION_ROUTE}`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        OPTIONS,
      );

      const [cleared] = served.headers.getSetCookie();
      expect(cleared).toMatch(new RegExp(`^${SESSION}=;`));
      expect(cleared).not.toMatch(/; Secure(;|$)/i);
    });

    it("clears only this project's dead session cookie", async () => {
      sessionsMe(new Response(null, { status: 401 }));

      const served = await serve(
        `${ORIGIN}${SESSION_ROUTE}`,
        {
          headers: {
            cookie: `${SHARED}=console; zitadel_session_${OTHER_PROJECT}=other; ${SESSION}=dead`,
          },
        },
        OPTIONS,
      );

      const cleared = served.headers.getSetCookie();
      expect(cleared).toHaveLength(1);
      expectCleared(cleared[0], SESSION);
    });

    it("asks the backend for the session in this app's project", async () => {
      const calls = captureFetch(() => Response.json({ project_id: PROJECT, user_id: "u1" }));

      await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        OPTIONS,
      );

      expect(new URL(calls[0]?.url ?? "").searchParams.get("project_id")).toBe(PROJECT);
    });

    it("does not sign in a session the backend refuses for this project", async () => {
      sessionsMe(
        Response.json(
          { code: "sess.project_mismatch", message: "The session belongs to a different project." },
          { status: 403 },
        ),
      );

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SHARED}=opaque-session-token` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expect(served.headers.get("set-cookie")).toBeNull();
    });

    it.each([
      ["another project", OTHER_PROJECT],
      ["no project", undefined],
    ])("does not sign in a JWT issued for %s", async (_l, aud) => {
      const sign = signer();
      const token = sign({ aud });

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SHARED}=${token}` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
    });

    // Without this, the cases above could pass because the shared cookie is never read as a JWT
    // at all, rather than because its audience was refused.
    it("signs in a JWT for this project under the shared name", async () => {
      const sign = signer();
      const token = sign();

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SHARED}=${token}` } },
        OPTIONS,
      );

      expect(served.auth).toMatchObject({ isAuthenticated: true });
    });

    it.each([
      ["that has expired", { exp: ts(-10) }],
      ["from another issuer", { iss: "http://evil.example" }],
      ["that is not valid yet", { nbf: ts(600) }],
    ])("does not sign in a JWT %s", async (_l, claims) => {
      const sign = signer();
      const token = sign(claims);

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${token}` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
      expect(served.auth?.isAuthenticated ?? false).toBe(false);
    });

    it("does not sign in a Bearer JWT issued for another project", async () => {
      const sign = signer();
      const token = sign({ aud: OTHER_PROJECT });

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { authorization: `Bearer ${token}` } },
        OPTIONS,
      );

      expect(served.status).toBe(302);
    });

    it("keeps the cookie of a JWT issued for another project", async () => {
      const sign = signer();
      const token = sign({ aud: OTHER_PROJECT });

      const served = await serve(
        `${ORIGIN}/`,
        { headers: { cookie: `${SHARED}=${token}` } },
        OPTIONS,
      );

      expect(served.headers.get("set-cookie")).toBeNull();
    });

    // The Bearer token and the cookie are separate credentials: a Bearer token
    // that is not this app's neither signs anyone in nor costs the cookie.
    it("signs in by the session cookie behind a Bearer JWT of another project", async () => {
      const sign = signer();
      const bearer = sign({ sub: "bearer-user", aud: OTHER_PROJECT });
      const cookie = sign({ sub: "cookie-user" });

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { authorization: `Bearer ${bearer}`, cookie: `${SESSION}=${cookie}` } },
        OPTIONS,
      );

      expect(served.auth).toMatchObject({ isAuthenticated: true, session: { token: cookie } });
      expect(served.headers.get("set-cookie")).toBeNull();
    });

    it("signs in a JWT whose audience includes this project", async () => {
      const sign = signer();
      const token = sign({ aud: ["https://api.example.com", PROJECT] });

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${token}` } },
        OPTIONS,
      );

      expect(served.answered).toBe(false);
      expect(served.auth).toMatchObject({ isAuthenticated: true, session: { token } });
    });

    // Without a project there is nothing to hold a session against.
    it("signs in no one when no project is configured", async () => {
      sessionsMe(Response.json({ project_id: PROJECT, user_id: "u1" }));

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SHARED}=opaque-session-token` } },
        { ...OPTIONS, ...configureProject(undefined, undefined) },
      );

      expect(served.status).toBe(302);
    });

    it.each([
      ["the configuration", PROJECT, OTHER_PROJECT],
      ["the environment", undefined, PROJECT],
    ])("holds sessions to the project from %s", async (_l, configured, environment) => {
      sessionsMe(Response.json({ project_id: PROJECT, user_id: "u1" }));

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        { ...OPTIONS, ...configureProject(configured, environment) },
      );

      expect(served.auth?.isAuthenticated).toBe(true);
    });

    it.each([
      ["GET", "/__nextgen/api/v1/sessions/me"],
      ["DELETE", "/__nextgen/api/v1/sessions/me"],
      ["POST", "/__nextgen/api/v1/flows"],
      ["POST", "/__nextgen/api/v1/flows/flow_1/submit"],
      ["POST", "/__nextgen/flows"],
      ["GET", "/__nextgen/projects"],
      ["GET", "/__nextgen/api/v1/sessions/exchange"],
      ["POST", "/__nextgen/api/v1/sessions/exchange/extra"],
    ])("does not attach the project secret to %s %s", async (method, pathname) => {
      const calls = captureFetch();

      await serve(
        `${ORIGIN}${pathname}`,
        { method },
        { ...PROXY, ...configureSecret("project-secret") },
      );

      expect(calls[0]?.headers.has("authorization")).toBe(false);
    });

    it("attaches the project secret only to POST /sessions/exchange, ignoring the query", async () => {
      const calls = captureFetch();

      await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/exchange?source=browser`,
        { method: "POST" },
        { ...PROXY, ...configureSecret("project-secret") },
      );

      expect(calls[0]?.headers.get("authorization")).toBe("Bearer project-secret");
    });

    it("preserves the upstream session cache policy", async () => {
      captureFetch(
        () =>
          new Response("{}", { status: 200, headers: { "cache-control": "private, no-store" } }),
      );

      const served = await serve(`${ORIGIN}/__nextgen/api/v1/sessions/me`, {}, PROXY);

      expect(served.headers.get("cache-control")).toBe("private, no-store");
    });

    it("keeps the path but never the internal host of an upstream redirect", async () => {
      captureFetch(
        () =>
          new Response("{}", {
            status: 302,
            headers: {
              "content-type": "application/json",
              location: "http://internal-auth.corp:4000/callback",
            },
          }),
      );

      const served = await serve(`${ORIGIN}/__nextgen/v1/flows`, {}, PROXY);

      // Only the path is taken, so the upstream's own host never reaches the browser.
      expect(served.headers.get("location")).toBe("http://localhost:3000/callback");
      expect(served.headers.get("location")).not.toContain("internal-auth.corp");
      expect(served.headers.get("content-type")).toBe("application/json");
    });

    it("ignores a client-injected x-middleware-override-headers", async () => {
      const calls = captureFetch();

      const served = await serve(
        `${ORIGIN}/__nextgen/v1/flows`,
        { headers: { "x-middleware-override-headers": "x-evil-header,x-another-evil" } },
        PROXY,
      );

      expect(calls).toHaveLength(1);
      expect(served.headers.get("x-middleware-override-headers")).toBeNull();
    });

    it("proxies an exact match of proxyPath", async () => {
      const calls = captureFetch();

      const served = await serve(`${ORIGIN}/__nextgen`, {}, PROXY);

      expect(calls).toHaveLength(1);
      expect(served.status).toBe(200);
    });

    it("proxies paths under proxyPath", async () => {
      const calls = captureFetch();

      const served = await serve(`${ORIGIN}/__nextgen/v1/flows`, {}, PROXY);

      expect(calls).toHaveLength(1);
      expect(served.status).toBe(200);
    });

    it("tells the server the proxy path and the login page, whatever the client sent", async () => {
      const calls = captureFetch();

      await serve(
        `${ORIGIN}/__nextgen/oauth/${PROJECT}/authorize?client_id=app`,
        { headers: { "x-forwarded-prefix": "/forged", "x-zitadel-login-path": "/forged" } },
        { ...APP_PROXY, loginPath: "/signin?from=app" },
      );

      expect(calls[0]?.url).toBe(`http://localhost:4000/oauth/${PROJECT}/authorize?client_id=app`);
      expect(calls[0]?.headers.get("x-forwarded-prefix")).toBe("/__nextgen");
      expect(calls[0]?.headers.get("x-zitadel-login-path")).toBe("/signin");
    });

    it("proxies the metadata of this project's OAuth issuer from its well-known path", async () => {
      const calls = captureFetch();

      const served = await serve(
        `${ORIGIN}/.well-known/oauth-authorization-server/__nextgen/oauth/${PROJECT}`,
        {},
        APP_PROXY,
      );

      expect(served.status).toBe(200);
      expect(calls[0]?.url).toBe(
        `http://localhost:4000/.well-known/oauth-authorization-server/oauth/${PROJECT}`,
      );
      expect(calls[0]?.headers.get("x-forwarded-prefix")).toBe("/__nextgen");
    });

    it("answers 404 for another project's OAuth issuer without asking the server", async () => {
      const calls = captureFetch();

      const metadata = await serve(
        `${ORIGIN}/.well-known/oauth-authorization-server/__nextgen/oauth/${OTHER_PROJECT}`,
        {},
        APP_PROXY,
      );
      const endpoint = await serve(
        `${ORIGIN}/__nextgen/oauth/${OTHER_PROJECT}/authorize`,
        {},
        APP_PROXY,
      );

      // The server's own answer for an issuer it does not serve.
      const refusal = {
        error: "invalid_request",
        error_description: "no authorization server at this issuer",
      };
      expect(metadata.status).toBe(404);
      expect(JSON.parse(metadata.body)).toEqual(refusal);
      expect(metadata.headers.get("content-type")).toContain("application/json");
      expect(endpoint.status).toBe(404);
      expect(JSON.parse(endpoint.body)).toEqual(refusal);
      expect(calls).toHaveLength(0);
    });

    it("refuses a request that carries the auth header", async () => {
      const served = await serve(
        `${ORIGIN}/`,
        { headers: { "x-zitadel-auth-token": "forged" } },
        OPTIONS,
      );

      expect(served.answered).toBe(true);
      expect(served.status).toBe(400);
    });

    it("refuses a request that carries the auth header on an ignored route", async () => {
      const served = await serve(
        `${ORIGIN}/health`,
        { headers: { "x-zitadel-auth-token": "forged" } },
        { ...OPTIONS, ignoredRoutes: ["/health"] },
      );

      expect(served.answered).toBe(true);
      expect(served.status).toBe(400);
    });

    it("lets a request without the auth header through", async () => {
      const served = await serve(`${ORIGIN}/`, {}, OPTIONS);

      expect(served.answered).toBe(false);
      expect(served.status).toBe(200);
    });

    // An app that reads its secret from a secrets manager at runtime passes it in.
    it.each([
      ["the configuration", "sk_configured", "sk_environment", "Bearer sk_configured"],
      ["the environment", undefined, "sk_environment", "Bearer sk_environment"],
      ["nothing", undefined, undefined, null],
    ])("sends the exchange bearer from %s", async (_l, configured, environment, expected) => {
      const calls = captureFetch(() => Response.json({ session_id: "s1" }));

      await serve(
        `${ORIGIN}/__nextgen/api/v1/sessions/exchange`,
        { method: "POST" },
        { ...PROXY, ...configureSecret(configured, environment) },
      );

      expect(calls[0]?.headers.get("authorization")).toBe(expected);
    });

    it.each([
      ["the option", "http://option.test:4000", "http://env.test:4000", "http://option.test:4000/"],
      ["ZITADEL_URL", undefined, "http://env.test:4000", "http://env.test:4000/"],
    ])("proxies to the backend from %s", async (_l, option, environment, expected) => {
      vi.stubEnv("ZITADEL_URL", environment);
      const calls = captureFetch();

      await serve(`${ORIGIN}/__nextgen/v1/flows`, {}, { url: option });

      expect(calls[0]?.url.startsWith(expected)).toBe(true);
    });

    it("proxies to a backend url given with a trailing slash", async () => {
      vi.stubEnv("ZITADEL_URL", "http://env.test:4000/");
      const calls = captureFetch();

      await serve(`${ORIGIN}/__nextgen/v1/flows`, {}, { url: "http://option.test:4000/" });
      await serve(`${ORIGIN}/__nextgen/v1/flows`, {}, {});

      expect(calls.map(({ url }) => url)).toEqual([
        "http://option.test:4000/v1/flows",
        "http://env.test:4000/v1/flows",
      ]);
    });

    it("verifies a JWT against a backend url given with a trailing slash", async () => {
      const sign = signer();
      const token = sign();

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=${token}` } },
        { ...OPTIONS, url: "http://localhost:4000/" },
      );

      expect(served.auth).toMatchObject({ isAuthenticated: true, session: { token } });
      expect(fetch).toHaveBeenCalledWith("http://localhost:4000/auth/keys", expect.anything());
    });

    it("asks the session probe at a backend url given with a trailing slash", async () => {
      const calls = captureFetch(() => Response.json({ project_id: PROJECT, user_id: "u1" }));

      const served = await serve(
        `${ORIGIN}/admin`,
        { headers: { cookie: `${SESSION}=opaque-session-token` } },
        { ...OPTIONS, url: "http://localhost:4000/" },
      );

      expect(served.auth?.isAuthenticated).toBe(true);
      expect(calls[0]?.url).toBe(`http://localhost:4000/api/v1/sessions/me?project_id=${PROJECT}`);
    });
  });

  describe("vouching", () => {
    /** The flow `POST /flows` starts, and the cookie that holds it. */
    const FLOW = "flow_1";
    const FLOW_COOKIE = `_zflow_${FLOW}=sealed-start; Path=/; Max-Age=600; HttpOnly; SameSite=Strict`;
    /** The cookie the vouch leaves: cleared, as for any flow that finished. */
    const FLOW_DONE = `_zflow_${FLOW}=; Path=/; Max-Age=0; HttpOnly; SameSite=Strict`;
    /** An older flow's cookie that the start clears. */
    const OLDER_CLEARED = "_zflow_flow_0=; Path=/; Max-Age=0; HttpOnly; SameSite=Strict";
    const STARTED = { id: FLOW, step: { name: "identifier", purpose: "login" } };
    const VOUCHED = {
      id: FLOW,
      step: { name: "done", complete: "show" },
      handoff_token: "handoff",
      vouch: { user_id: "user_1", created: true },
    };
    const CLIENT: ServeOptions = { clientId: "web", clientSecret: "web-secret" };
    /** The browser's own request to the widget's start, from a page of the app. */
    const FROM_APP = { "sec-fetch-site": "same-origin", cookie: "app_session=ana" };

    interface Call {
      readonly url: string;
      readonly method: string;
      readonly headers: Headers;
      readonly body: string;
    }

    /**
     * Answers `POST /flows` with `started` and `POST /flows/{id}/vouch` with `vouched`, and
     * records every call.
     */
    function backend(
      vouched: () => Response = () =>
        Response.json(VOUCHED, { headers: [["set-cookie", FLOW_DONE]] }),
      started: () => Response = () =>
        Response.json(STARTED, {
          status: 201,
          headers: [
            ["set-cookie", FLOW_COOKIE],
            ["set-cookie", OLDER_CLEARED],
          ],
        }),
    ): Call[] {
      const calls: Call[] = [];
      vi.stubGlobal(
        "fetch",
        vi.fn(async (url: string | URL, init?: RequestInit) => {
          const call = {
            url: String(url),
            method: init?.method ?? "GET",
            headers: new Headers(init?.headers),
            body: typeof init?.body === "string" ? init.body : "",
          };
          calls.push(call);
          return new URL(call.url).pathname.endsWith("/vouch") ? vouched() : started();
        }),
      );
      return calls;
    }

    beforeEach(() => {
      vi.restoreAllMocks();
    });

    afterEach(() => {
      vi.unstubAllGlobals();
      vi.unstubAllEnvs();
    });

    it("signs in the user the app's session names, on the flow the widget starts", async () => {
      const calls = backend();
      const seen: Request[] = [];
      const vouch = vi.fn(async (request: Request) => {
        seen.push(request);
        return { id: "u_8812", email: "ana@example.com", name: "Ana Lima" };
      });

      const served = await serve(
        `${ORIGIN}/__nextgen/api/v1/flows`,
        { method: "POST", headers: FROM_APP },
        { ...OPTIONS, ...CLIENT, vouch },
      );

      expect(served.status).toBe(200);
      expect(JSON.parse(served.body)).toEqual(VOUCHED);
      // The app reads its own session from the browser's request.
      expect(seen[0]?.headers.get("cookie")).toContain("app_session=ana");
      const call = calls[1];
      expect(call?.method).toBe("POST");
      expect(call?.url).toBe(`http://localhost:4000/api/v1/flows/${FLOW}/vouch`);
      expect(call?.headers.get("authorization")).toBe(`Basic ${btoa("web:web-secret")}`);
      // The flow's cookie alone binds the call to this browser's flow.
      expect(call?.headers.get("cookie")).toBe(`_zflow_${FLOW}=sealed-start`);
      expect(JSON.parse(call?.body ?? "")).toEqual({
        user: { id: "u_8812", email: "ana@example.com", name: "Ana Lima" },
      });
      // The start's flow cookie gives way to the vouch's; an older flow's clear stays.
      const setCookies = served.headers.getSetCookie();
      expect(setCookies).toContain(FLOW_DONE);
      expect(setCookies).toContain(OLDER_CLEARED);
      expect(setCookies).not.toContain(FLOW_COOKIE);
      expect(served.headers.get("authorization")).toBeNull();
    });

    it("reads the client from ZITADEL_CLIENT_ID and ZITADEL_CLIENT_SECRET", async () => {
      vi.stubEnv("ZITADEL_CLIENT_ID", "env-web");
      vi.stubEnv("ZITADEL_CLIENT_SECRET", "env-secret");
      const calls = backend();

      await serve(
        `${ORIGIN}/__nextgen/api/v1/flows`,
        { method: "POST", headers: FROM_APP },
        { ...OPTIONS, vouch: () => ({ id: "u_8812" }) },
      );

      expect(calls[1]?.headers.get("authorization")).toBe(`Basic ${btoa("env-web:env-secret")}`);
    });

    it("hands back the start when no one is signed in to the app", async () => {
      const calls = backend();

      const served = await serve(
        `${ORIGIN}/__nextgen/api/v1/flows`,
        { method: "POST", headers: FROM_APP },
        { ...OPTIONS, ...CLIENT, vouch: () => null },
      );

      expect(served.status).toBe(201);
      expect(JSON.parse(served.body)).toEqual(STARTED);
      expect(served.headers.getSetCookie()).toContain(FLOW_COOKIE);
      expect(calls).toHaveLength(1);
    });

    it.each([
      [404, "vouch.user_unknown"],
      [409, "vouch.email_taken"],
      [401, "vouch.client_unauthorized"],
    ])("hands back the start when the server answers %i %s", async (status, code) => {
      vi.spyOn(console, "error").mockImplementation(() => undefined);
      backend(() => Response.json({ code, message: "refused" }, { status }));

      const served = await serve(
        `${ORIGIN}/__nextgen/api/v1/flows`,
        { method: "POST", headers: FROM_APP },
        { ...OPTIONS, ...CLIENT, vouch: () => ({ id: "u_8812" }) },
      );

      expect(served.status).toBe(201);
      expect(JSON.parse(served.body)).toEqual(STARTED);
      expect(served.headers.getSetCookie()).toContain(FLOW_COOKIE);
    });

    it("hands back the start when the callback throws", async () => {
      const logged = vi.spyOn(console, "error").mockImplementation(() => undefined);
      const calls = backend();

      const served = await serve(
        `${ORIGIN}/__nextgen/api/v1/flows`,
        { method: "POST", headers: FROM_APP },
        {
          ...OPTIONS,
          ...CLIENT,
          vouch: () => {
            throw new Error("session store down");
          },
        },
      );

      expect(served.status).toBe(201);
      expect(calls).toHaveLength(1);
      expect(logged).toHaveBeenCalled();
    });

    it("never vouches for a start another site made the browser send", async () => {
      const calls = backend();
      const vouch = vi.fn(() => ({ id: "u_8812" }));

      const served = await serve(
        `${ORIGIN}/__nextgen/api/v1/flows`,
        { method: "POST", headers: { ...FROM_APP, "sec-fetch-site": "cross-site" } },
        { ...OPTIONS, ...CLIENT, vouch },
      );

      expect(served.status).toBe(201);
      expect(vouch).not.toHaveBeenCalled();
      expect(calls).toHaveLength(1);
    });

    it("does not vouch without the client's credentials", async () => {
      const calls = backend();
      const vouch = vi.fn(() => ({ id: "u_8812" }));

      await serve(
        `${ORIGIN}/__nextgen/api/v1/flows`,
        { method: "POST", headers: FROM_APP },
        { ...OPTIONS, clientId: "web", vouch },
      );

      expect(vouch).not.toHaveBeenCalled();
      expect(calls).toHaveLength(1);
    });

    it("does not vouch on a flow that is not a sign-in, or that already finished", async () => {
      const vouch = vi.fn(() => ({ id: "u_8812" }));
      for (const step of [
        { name: "reauth", purpose: "reauth" },
        { name: "done", purpose: "login", complete: "show" },
      ]) {
        const calls = backend(undefined, () =>
          Response.json(
            { id: FLOW, step },
            { status: 201, headers: [["set-cookie", FLOW_COOKIE]] },
          ),
        );

        const served = await serve(
          `${ORIGIN}/__nextgen/api/v1/flows`,
          { method: "POST", headers: FROM_APP },
          { ...OPTIONS, ...CLIENT, vouch },
        );

        expect(served.status).toBe(201);
        expect(calls).toHaveLength(1);
      }
      expect(vouch).not.toHaveBeenCalled();
    });

    it("does not vouch on any other call through the proxy", async () => {
      const calls = backend();
      const vouch = vi.fn(() => ({ id: "u_8812" }));

      await serve(
        `${ORIGIN}/__nextgen/api/v1/flows/${FLOW}/submit`,
        { method: "POST", headers: FROM_APP },
        { ...OPTIONS, ...CLIENT, vouch },
      );

      expect(vouch).not.toHaveBeenCalled();
      expect(calls).toHaveLength(1);
    });
  });
}
