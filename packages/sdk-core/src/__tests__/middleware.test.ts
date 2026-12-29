import { createSign, generateKeyPairSync } from "node:crypto";
import { readFileSync } from "node:fs";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { gzipSync } from "node:zlib";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { clearJwksCache } from "../jwt.js";
import {
  HOP_BY_HOP,
  SERVER_SESSION_COOKIE,
  checkOpaqueSessionToken,
  clearSessionCheckCache,
  filterResponseHeaders,
  assertLoginPath,
  assertSignInOptions,
  decideEnsureAuthenticated,
  decideEnsureUnauthenticated,
  loginRedirectUrl,
  matchesProtectedRoutes,
  matchesRoutes,
  jwtNamesProject,
  proxyRoute,
  proxySessionCookies,
  refusedProxyResponse,
  requiresProjectSecret,
  resolveSession,
  serializeSessionCookie,
  serverSessionCookieName,
  sessionCookieName,
  type ZitadelEnsureAuthenticatedOptions,
  type ZitadelProxiedRequest,
  type ZitadelResolveSessionOptions,
} from "../middleware.js";

const LOCAL_PATHS: [string, string, string][] = [
  [
    "a path with a query and a fragment",
    "/admin/users?tab=roles#top",
    "/admin/users?tab=roles#top",
  ],
  ["the root", "/", "/"],
];

const DOT_SEGMENT_PATHS: [string, string, string][] = [
  ["a parent segment that stays a path", "/a/../dashboard", "/dashboard"],
];

const HOSTILE_PATHS: [string, string][] = [
  ["a protocol-relative URL", "//evil.example"],
  ["a backslash after the slash", "/\\evil.example"],
  ["a tab between the slashes", "/\t/evil.example"],
  ["a dot segment that collapses to two slashes", "/.//evil.example"],
  ["an absolute URL on another origin", "https://evil.example/dashboard"],
];

/**
 * Sign-in options that are refused, as `[name, options]`. A value that starts with `secret-` must
 * not reach the error message.
 */
const REFUSED_OPTIONS: [string, ZitadelEnsureAuthenticatedOptions][] = [
  ["an account name of 255 characters", { accountName: `secret-${"a".repeat(248)}` }],
  ["an account name with a control character", { accountName: "secret-ada\n" }],
  ["a team id of 129 characters", { teamId: `secret-${"t".repeat(122)}` }],
];

/** The CPU time since `started`: a busy machine stretches wall-clock time, and not this. */
function cpuMilliseconds(started: NodeJS.CpuUsage): number {
  const { user, system } = process.threadCpuUsage(started);
  return (user + system) / 1000;
}

/** The upstream response headers for one proxied call. */
function upstream(entries: Record<string, string>): Headers {
  return new Headers(entries);
}

const APP = "https://app.example.com";
/** The callback the provider returns the browser to. */
const CALLBACK = `${APP}/__nextgen/idp/google/callback?code=abc`;

describe("filterResponseHeaders", () => {
  it("forwards a redirect that already points at this app", () => {
    // The identity-provider callback answers `303` back to the page the
    // sign-in started on. It is a top-level navigation with no JavaScript in
    // the loop, so dropping this header leaves the browser on an empty page.
    const filtered = filterResponseHeaders(
      upstream({ location: `${APP}/login?flow=flow_123` }),
      CALLBACK,
    );

    expect(filtered.get("location")).toBe(`${APP}/login?flow=flow_123`);
  });

  it("resolves a path-relative redirect against the request, not the origin root", () => {
    // RFC 3986 §5: a relative reference resolves against the URL it came from.
    // `next?flow=x` answered to `/__nextgen/idp/google/callback` means a sibling of
    // that path, and resolving from `/` would send the browser elsewhere.
    expect(
      filterResponseHeaders(upstream({ location: "next?flow=x" }), CALLBACK).get("location"),
    ).toBe(`${APP}/__nextgen/idp/google/next?flow=x`);
  });

  it("keeps a query-only reference on the same path", () => {
    expect(filterResponseHeaders(upstream({ location: "?flow=x" }), CALLBACK).get("location")).toBe(
      `${APP}/__nextgen/idp/google/callback?flow=x`,
    );
  });

  it("makes a root-relative redirect absolute, because Next rejects a relative one", () => {
    expect(
      filterResponseHeaders(upstream({ location: "/login?flow=x" }), CALLBACK).get("location"),
    ).toBe(`${APP}/login?flow=x`);
  });

  it("keeps the path but never the origin an upstream named", () => {
    // The whole point of the original strip: an internal hostname must never
    // reach the browser. Discarding the origin also means a deployment behind
    // a proxy that rewrites the host still works, instead of having its
    // redirect dropped for naming an origin this process cannot recognise.
    expect(
      filterResponseHeaders(
        upstream({ location: "http://zitadel.internal:8080/login?flow=x" }),
        CALLBACK,
      ).get("location"),
    ).toBe(`${APP}/login?flow=x`);
  });

  it("cannot be turned into a redirect off this app", () => {
    // Including the protocol-relative form, which resolves to another origin
    // and is the shape an open redirect would take.
    for (const location of ["https://evil.com/x", "//evil.com/x"]) {
      expect(
        filterResponseHeaders(upstream({ location }), CALLBACK).get("location"),
        location,
      ).toBe(`${APP}/x`);
    }
  });

  it("keeps a path that starts with several slashes on this app", () => {
    for (const location of [
      "https://zitadel.internal//evil.com/x",
      "https://zitadel.internal///evil.com/x",
      "https://zitadel.internal/\\evil.com/x",
      "//zitadel.internal//evil.com/x",
    ]) {
      expect(
        filterResponseHeaders(upstream({ location }), CALLBACK).get("location"),
        location,
      ).toBe(`${APP}/evil.com/x`);
    }
  });

  it("drops a redirect when the caller names no request URL", () => {
    expect(filterResponseHeaders(upstream({ location: `${APP}/login` })).has("location")).toBe(
      false,
    );
  });

  it("drops a location that is not a URL at all", () => {
    expect(
      filterResponseHeaders(upstream({ location: "http://[" }), CALLBACK).has("location"),
    ).toBe(false);
  });

  it("still strips set-cookie and hop-by-hop headers, and keeps the rest", () => {
    const filtered = filterResponseHeaders(
      upstream({
        "content-type": "application/json",
        "set-cookie": "a=1",
        connection: "keep-alive",
      }),
      CALLBACK,
    );

    expect(filtered.get("content-type")).toBe("application/json");
    expect(filtered.has("set-cookie")).toBe(false);
    expect(filtered.has("connection")).toBe(false);
  });

  it("strips content-encoding, because fetch has already decoded the body", () => {
    const filtered = filterResponseHeaders(
      upstream({ "content-type": "application/json", "content-encoding": "gzip" }),
      CALLBACK,
    );

    expect(filtered.has("content-encoding")).toBe(false);
  });
});

describe("matchesRoutes", () => {
  it.each([
    ["/profile", ["/profile"]],
    ["/profile/", ["/profile"]],
    ["/profile", ["/profile/"]],
    ["/profile//", ["/profile"]],
    ["/", ["/"]],
    ["/admin/users", ["/admin*"]],
    ["/admin", ["/admin*"]],
    ["/%61dmin", ["/admin*"]],
    ["/%61dmin", ["/admin"]],
    ["/%61dmin/", ["/admin"]],
    ["/ad%6Din/x", ["/admin*"]],
    ["/admin%2Fx", ["/admin*"]],
    ["/%E0%A4%A", ["/%E0%A4%A"]],
  ])("matches %s against %j", (pathname, routes) => {
    expect(matchesRoutes(pathname, routes)).toBe(true);
  });

  it.each([
    ["/profiles", ["/profile"]],
    ["/profile/edit", ["/profile"]],
    ["/", ["/profile"]],
    ["/profile", ["/"]],
    ["/other", ["/admin*"]],
    ["/profile", []],
    ["/%2561dmin", ["/admin*"]],
    ["/%2561dmin", ["/admin"]],
    ["/admin%2Fx", ["/admin"]],
    ["/%E0%A4%A", ["/admin*"]],
  ])("does not match %s against %j", (pathname, routes) => {
    expect(matchesRoutes(pathname, routes)).toBe(false);
  });

  it("treats a path of only slashes as the root", () => {
    expect(matchesRoutes("///", ["/"])).toBe(true);
  });

  // The pathname is attacker-controlled. A backtracking trailing-slash regex
  // takes quadratic time on a long run of slashes; this must stay linear.
  it("matches a pathname of many slashes in linear time", () => {
    const pathname = `/${"/".repeat(200_000)}x`;
    const started = process.threadCpuUsage();

    expect(matchesRoutes(pathname, ["/profile"])).toBe(false);
    expect(cpuMilliseconds(started)).toBeLessThan(250);
  });
});

describe("matchesProtectedRoutes", () => {
  it.each([
    ["/profile", ["/profile"]],
    ["/profile/", ["/profile"]],
    ["/%E0%A4%A", ["/%E0%A4%A"]],
    ["/anything", ["*"]],
  ])("matches %s against %j, as matchesRoutes does", (pathname, routes) => {
    expect(matchesRoutes(pathname, routes)).toBe(true);
    expect(matchesProtectedRoutes(pathname, routes)).toBe(true);
  });

  it.each([
    ["another case", "/PROFILE", ["/profile"]],
    ["another case in the pattern", "/profile", ["/Profile"]],
    ["an escaped capital", "/%50rofile", ["/profile"]],
    ["another case under a wildcard", "/ADMIN/users", ["/admin*"]],
    ["another case under a wildcard with a slash", "/ADMIN/", ["/admin/*"]],
    ["another case beyond ASCII", "/%C3%9Cber", ["/\u00fcber"]],
    ["an escaped question mark", "/profile%3F", ["/profile"]],
    ["an escaped query", "/profile%3Fx=1", ["/profile"]],
    ["an escaped fragment", "/profile%23x", ["/profile"]],
    ["an escaped space at the end", "/profile%20", ["/profile"]],
    ["an escaped tab", "/pro%09file", ["/profile"]],
    ["an escaped null", "/pro%00file", ["/profile"]],
    ["an escaped slash", "/admin%2Fusers", ["/admin/*"]],
    ["an escaped slash in front", "/%2Fprofile", ["/profile"]],
    ["an escaped backslash", "/%5Cprofile", ["/profile"]],
    ["two slashes", "/admin//users", ["/admin/users"]],
    ["an escaped parent segment", "/login/..%2Fprofile", ["/profile"]],
    ["a malformed escape behind the match", "/%41dmin/%FF", ["/admin*"]],
    ["a segment that Next.js prefetches", "/profile.segments/_full.segment", ["/profile"]],
    ["a segment of the index page", "/index.segments/_tree.segment.rsc", ["/"]],
    ["the payload of a cached page of Nuxt", "/profile/_payload.json", ["/profile"]],
    ["the payload of a cached page as a script", "/profile/_payload.js", ["/profile"]],
    ["the payload of the index page", "/_payload.json", ["/"]],
    ["an escaped star", "/Files/%2A", ["/files/*"]],
    ["a star for an escaped one", "/Files/*", ["/files/%2A"]],
  ])("matches %s: %s against %j", (_name, pathname, routes) => {
    expect(matchesProtectedRoutes(pathname, routes)).toBe(true);
  });

  it.each([
    ["/", ["/profile"]],
    ["/profiles", ["/profile"]],
    ["/PROFILES", ["/profile"]],
    ["/profile/edit", ["/profile"]],
    ["/Admin", ["/admin/*"]],
    ["/blog/what%3F", ["/blog"]],
    ["/blog/what%3Fprofile", ["/profile"]],
    ["/search%20profile", ["/profile"]],
    ["/profile", ["/"]],
    ["/profile", ["profile"]],
    ["/files/report", ["/files/%2A"]],
    ["/", [""]],
    ["/profile", []],
  ])("does not match %s against %j", (pathname, routes) => {
    expect(matchesProtectedRoutes(pathname, routes)).toBe(false);
  });

  it.each([
    ["slashes", "/"],
    ["escaped slashes", "%2F"],
    ["parent segments", "..%2F"],
    ["malformed escapes", "%F"],
    ["prefetched segments", ".segments/"],
  ])("matches a pathname of many %s in linear time", (_name, part) => {
    const pathname = `/${part.repeat(50_000)}x`;
    const started = process.threadCpuUsage();

    expect(matchesProtectedRoutes(pathname, ["/profile"])).toBe(false);
    expect(cpuMilliseconds(started)).toBeLessThan(250);
  });
});

describe("loginRedirectUrl", () => {
  /** The path `<zitadel-login>` reads back from the login page's `next`. */
  const nextOf = (url: URL): string | null => url.searchParams.get("next");

  it("puts the path of a request without a query in next", () => {
    expect(loginRedirectUrl("/login", `${APP}/admin`).href).toBe(`${APP}/login?next=%2Fadmin`);
  });

  it("carries the query string in next", () => {
    expect(loginRedirectUrl("/login", `${APP}/admin?tab=x`).href).toBe(
      `${APP}/login?next=%2Fadmin%3Ftab%3Dx`,
    );
  });

  it("keeps the query exactly as it was sent", () => {
    // `%20` and `+` both read as a space to URLSearchParams, but not to every
    // app, and a bare `flag` is not `flag=`: re-encoding would change them.
    const url = loginRedirectUrl("/login", `${APP}/search?q=a%20b+c&flag&tags=x,y`);

    expect(nextOf(url)).toBe("/search?q=a%20b+c&flag&tags=x,y");
  });

  it.each([
    ["/admin?next=%2Fbilling", "/admin"],
    ["/admin?tab=x&next=%2Fbilling", "/admin?tab=x"],
    ["/admin?next=a&tab=x&next=b", "/admin?tab=x"],
    ["/admin?next&tab=x", "/admin?tab=x"],
    ["/admin?ne%78t=%2Fbilling&tab=x", "/admin?tab=x"],
  ])("leaves the request's own next out of %s", (requested, expected) => {
    expect(nextOf(loginRedirectUrl("/login", `${APP}${requested}`))).toBe(expected);
  });

  it("keeps the query of loginPath and replaces a next of its own", () => {
    const url = loginRedirectUrl("/login?tab=sso&next=%2Fhome", `${APP}/admin?tab=x`);

    expect(url.pathname).toBe("/login");
    expect(url.searchParams.get("tab")).toBe("sso");
    expect(url.searchParams.getAll("next")).toEqual(["/admin?tab=x"]);
  });

  // SvelteKit makes `search` throw on the request event's URL while it
  // prerenders, so a protected page that gets prerendered must still redirect.
  it("never reads search on the URL it is given", () => {
    const requested = new URL(`${APP}/admin`);
    Object.defineProperty(requested, "search", {
      get() {
        throw new Error("Cannot access url.search on a page with prerendering enabled");
      },
    });

    expect(loginRedirectUrl("/login", requested).href).toBe(`${APP}/login?next=%2Fadmin`);
  });

  it("puts the sign-in options beside next, the same URL ensureAuthenticated() builds", () => {
    const url = loginRedirectUrl("/login", `${APP}/admin?tab=x`, {
      accountName: "ada@example.com",
      flowPurpose: "register",
      teamId: "team-1",
    });

    expect(Object.fromEntries(url.searchParams)).toEqual({
      account_name: "ada@example.com",
      flow_purpose: "register",
      team_id: "team-1",
      next: "/admin?tab=x",
    });
  });

  it("adds nothing when no option is set, so the query keeps its text", () => {
    expect(loginRedirectUrl("/login", `${APP}/admin?q=a%20b+c`, {}).href).toBe(
      loginRedirectUrl("/login", `${APP}/admin?q=a%20b+c`).href,
    );
  });

  it.each([
    ["a flowPurpose that is not a purpose", { flowPurpose: "foo" }],
    ["an accountName with a control character", { accountName: "ada\n@example.com" }],
    ["a teamId with a control character", { teamId: "team\n1" }],
  ])("refuses %s without echoing the value", (_name, options) => {
    let thrown: unknown;
    try {
      loginRedirectUrl("/login", `${APP}/admin`, options as never);
    } catch (error) {
      thrown = error;
    }

    expect(thrown).toMatchObject({ code: "E_ZITADEL_NAVIGATION_REFUSED" });
    expect(String((thrown as Error).message)).toContain("protectedRoutes");
    expect(String((thrown as Error).message)).not.toContain("example.com");
  });
});

describe("HOP_BY_HOP", () => {
  it("includes content-length, so a re-sent body gets the length the fetch implementation computes", () => {
    expect(HOP_BY_HOP.has("content-length")).toBe(true);
  });

  it("includes accept-encoding, so the upstream picks only a coding the proxy's fetch decodes", () => {
    expect(HOP_BY_HOP.has("accept-encoding")).toBe(true);
  });
});

describe("a compressed upstream answer", () => {
  let server: Server;
  let base: string;
  const exchanged = { session: { user_id: "usr_1" }, padding: "x".repeat(2048) };

  beforeEach(async () => {
    server = createServer((_req, res) => {
      const body = gzipSync(JSON.stringify(exchanged));
      res.writeHead(200, {
        "content-type": "application/json",
        "content-encoding": "gzip",
        "content-length": String(body.length),
      });
      res.end(body);
    });
    await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
    base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
  });

  afterEach(async () => {
    await new Promise((done) => server.close(done));
  });

  it("reaches the browser as the plain body fetch decoded, without a coding that claims otherwise", async () => {
    // A successful handoff exchange behind a compressing edge: fetch decodes
    // the body but keeps the header, so a forwarded `content-encoding: gzip`
    // made the browser fail to decode a 200 (#2466).
    const upstream = await fetch(`${base}/projects/proj_app/sessions/exchange`, { method: "POST" });
    const proxied = new Response(upstream.body, {
      status: upstream.status,
      headers: filterResponseHeaders(upstream.headers, CALLBACK),
    });

    expect(proxied.headers.has("content-encoding")).toBe(false);
    expect(proxied.headers.has("content-length")).toBe(false);
    expect(proxied.headers.get("content-type")).toBe("application/json");
    expect(await proxied.json()).toEqual(exchanged);
  });
});

describe("proxyRoute", () => {
  const options = {
    proxyPath: "/__nextgen",
    projectId: "proj_app",
    loginPath: "/login",
  };
  const METADATA = "/.well-known/oauth-authorization-server";

  it("sends a path under the proxy path to the server without the prefix", () => {
    expect(proxyRoute("/__nextgen/api/v1/flows", options)).toMatchObject({
      path: "/api/v1/flows",
      refused: false,
    });
    expect(proxyRoute("/__nextgen", options)).toMatchObject({ path: "", refused: false });
  });

  it("leaves every other path to the app", () => {
    expect(proxyRoute("/", options)).toBeUndefined();
    expect(proxyRoute("/__nextgen-evil/resource", options)).toBeUndefined();
    expect(proxyRoute("/.well-known/openid-configuration", options)).toBeUndefined();
    expect(proxyRoute(METADATA, options)).toBeUndefined();
    expect(proxyRoute(`${METADATA}/__nextgen/oauthx/proj_app`, options)).toBeUndefined();
  });

  it("forwards this project's OAuth issuer and what lies under it", () => {
    for (const path of [
      "/oauth/proj_app",
      "/oauth/proj_app/authorize",
      "/oauth/proj_app/.well-known/openid-configuration",
    ]) {
      expect(proxyRoute(`/__nextgen${path}`, options)).toMatchObject({ path, refused: false });
    }
    for (const path of [
      `${METADATA}/oauth/proj_app`,
      "/.well-known/openid-configuration/oauth/proj_app",
      "/oauth/proj_app/a%20b",
    ]) {
      expect(proxyRoute(`/__nextgen${path}`, options)).toMatchObject({ path, refused: false });
    }
  });

  it("forwards a path with a malformed escape that names no OAuth issuer", () => {
    expect(proxyRoute("/__nextgen/api/v1/%E0%A4%A", options)).toMatchObject({ refused: false });
    expect(proxyRoute("/__nextgen/oauth/proj_other/%E0%A4%A", options)?.refused).toBe(true);
  });

  it.each([
    ["another project's issuer", "/__nextgen/oauth/proj_other/authorize"],
    ["a project whose id starts with this one's", "/__nextgen/oauth/proj_app2/authorize"],
    ["the platform project's issuer", "/__nextgen/oauth"],
    ["the platform project's endpoints", "/__nextgen/oauth/authorize"],
    ["another project's metadata", `${METADATA}/__nextgen/oauth/proj_other`],
    ["the platform project's metadata", `${METADATA}/__nextgen/oauth`],
    ["a path under this project's metadata", `${METADATA}/__nextgen/oauth/proj_app/more`],
    ["another project's metadata under the proxy path", `/__nextgen${METADATA}/oauth/proj_other`],
    [
      "another project's discovery document under the proxy path",
      "/__nextgen/.well-known/openid-configuration/oauth/proj_other",
    ],
    ["the platform project's metadata under the proxy path", `/__nextgen${METADATA}/oauth`],
    ["an escaped oauth segment", "/__nextgen/%6Fauth/proj_other/authorize"],
    ["an escaped slash after oauth", "/__nextgen/oauth%2Fproj_other"],
    ["an escaped well-known segment", `/__nextgen/%2Ewell-known/x/oauth/proj_other`],
    ["an escaped form of this project's issuer", "/__nextgen/%6Fauth/proj_app/authorize"],
    [
      "a dot segment that leaves this project's issuer",
      "/__nextgen/oauth/proj_app/%2e%2e/proj_other",
    ],
  ])("refuses %s", (_name, pathname) => {
    expect(proxyRoute(pathname, options)?.refused).toBe(true);
  });

  it("maps this project's issuer metadata onto the server's path", () => {
    expect(proxyRoute(`${METADATA}/__nextgen/oauth/proj_app`, options)).toMatchObject({
      path: `${METADATA}/oauth/proj_app`,
      refused: false,
    });
  });

  it("refuses every OAuth path when the app has no project", () => {
    const anonymous = { ...options, projectId: undefined };
    expect(proxyRoute("/__nextgen/oauth/proj_app/authorize", anonymous)?.refused).toBe(true);
    expect(proxyRoute(`${METADATA}/__nextgen/oauth/proj_app`, anonymous)?.refused).toBe(true);
    expect(proxyRoute("/__nextgen/api/v1/flows", anonymous)?.refused).toBe(false);
  });

  it("follows a proxy path of the app's own", () => {
    const custom = { ...options, proxyPath: "/auth" };
    expect(proxyRoute(`${METADATA}/auth/oauth/proj_app`, custom)).toMatchObject({
      path: `${METADATA}/oauth/proj_app`,
      refused: false,
      headers: { "x-forwarded-prefix": "/auth" },
    });
    expect(proxyRoute(`${METADATA}/__nextgen/oauth/proj_app`, custom)).toBeUndefined();
  });

  it("names the proxy path and the login page's path in the headers", () => {
    expect(
      proxyRoute("/__nextgen/api/v1/flows", { ...options, loginPath: "/signin?from=app#top" })
        ?.headers,
    ).toEqual({ "x-forwarded-prefix": "/__nextgen", "x-zitadel-login-path": "/signin" });
  });

  describe("the app's server log", () => {
    /** A fresh copy of the module, which has warned about nothing yet. */
    async function fresh() {
      vi.resetModules();
      return (await import("../middleware.js")).proxyRoute;
    }
    let logged: ReturnType<typeof vi.spyOn>;
    beforeEach(() => {
      logged = vi.spyOn(console, "error").mockImplementation(() => {});
    });
    afterEach(() => {
      logged.mockRestore();
    });

    it("says once that no project is configured when an OAuth path is asked for", async () => {
      const route = await fresh();
      const anonymous = { ...options, projectId: undefined };

      route("/__nextgen/api/v1/flows", anonymous);
      expect(logged).not.toHaveBeenCalled();

      route("/__nextgen/oauth/proj_app/authorize", anonymous);
      route(`${METADATA}/__nextgen/oauth/proj_app`, anonymous);
      expect(logged).toHaveBeenCalledTimes(1);
      expect(logged.mock.calls[0]?.[0]).toContain("ZITADEL_PROJECT_ID");
    });

    it("says once that a proxy path of the app's own makes it no issuer", async () => {
      const route = await fresh();
      const custom = { ...options, proxyPath: "/auth" };

      route("/auth/api/v1/flows", custom);
      route("/auth/oauth/proj_other/authorize", custom);
      expect(logged).not.toHaveBeenCalled();

      route("/auth/oauth/proj_app/authorize", custom);
      route(`${METADATA}/auth/oauth/proj_app`, custom);
      expect(logged).toHaveBeenCalledTimes(1);
      expect(logged.mock.calls[0]?.[0]).toContain('"/auth"');
    });

    it("says nothing about another project's issuer", async () => {
      const route = await fresh();

      route("/__nextgen/oauth/proj_other/authorize", options);
      route("/__nextgen/oauth/proj_app/authorize", options);
      expect(logged).not.toHaveBeenCalled();
    });
  });
});

describe("refusedProxyResponse", () => {
  it("answers as the server does for an issuer it does not serve", async () => {
    const response = refusedProxyResponse();

    expect(response.status).toBe(404);
    expect(response.headers.get("content-type")).toBe("application/json");
    expect(response.headers.get("cache-control")).toBe("no-store");
    expect(await response.json()).toEqual({
      error: "invalid_request",
      error_description: "no authorization server at this issuer",
    });
  });
});

describe("requiresProjectSecret", () => {
  it("allows the secret on the handoff exchange", () => {
    expect(
      requiresProjectSecret("POST", "/projects/proj_app/sessions/exchange", new Headers()),
    ).toBe(true);
  });

  it("allows the secret on the handoff exchange under the API prefix", () => {
    expect(
      requiresProjectSecret("POST", "/api/v1/projects/proj_app/sessions/exchange", new Headers()),
    ).toBe(true);
  });

  it("matches the method case-insensitively", () => {
    expect(
      requiresProjectSecret("post", "/projects/proj_app/sessions/exchange", new Headers()),
    ).toBe(true);
  });

  it("allows the secret on a handoff exchange that the app makes itself", () => {
    const headers = new Headers({ "sec-fetch-site": "same-origin" });

    expect(requiresProjectSecret("POST", "/projects/proj_app/sessions/exchange", headers)).toBe(
      true,
    );
  });

  it("allows the secret when an older browser sends the origin of the app", () => {
    const headers = new Headers({
      origin: "https://app.example",
      "x-forwarded-host": "app.example",
    });

    expect(requiresProjectSecret("POST", "/projects/proj_app/sessions/exchange", headers)).toBe(
      true,
    );
  });

  it.each([
    ["https://evil.example", "app.example"],
    ["null", "app.example"],
    ["https://app.example", undefined],
  ])("withholds the secret when an older browser sends the origin %s to %s", (origin, host) => {
    const headers = new Headers({ origin });
    if (host !== undefined) {
      headers.set("x-forwarded-host", host);
    }

    expect(requiresProjectSecret("POST", "/projects/proj_app/sessions/exchange", headers)).toBe(
      false,
    );
  });

  it.each(["cross-site", "same-site", "none"])(
    "withholds the secret from a handoff exchange that the browser marks %s",
    (site) => {
      const headers = new Headers({ "sec-fetch-site": site });

      expect(requiresProjectSecret("POST", "/projects/proj_app/sessions/exchange", headers)).toBe(
        false,
      );
    },
  );

  it.each([
    ["GET", "/projects/proj_app/sessions/exchange"],
    ["PUT", "/projects/proj_app/sessions/exchange"],
    ["POST", "/v1/flows"],
    ["GET", "/v1/flows"],
    ["POST", "/projects/proj_app/sessions/exchange/"],
    ["POST", "/projects/proj_app/sessions/exchangex"],
    ["POST", "/sessions"],
    ["GET", "/api/v1/projects/proj_app/sessions/exchange"],
    ["POST", "/api/v1"],
    ["POST", "/api/v1/"],
    ["POST", "/api/v1x/projects/proj_app/sessions/exchange"],
    ["POST", "/api/projects/proj_app/sessions/exchange"],
    ["POST", "/api/v1/api/v1/projects/proj_app/sessions/exchange"],
    ["POST", "/v1/projects/proj_app/sessions/exchange"],
  ])("withholds the secret from %s %s", (method, pathname) => {
    expect(requiresProjectSecret(method, pathname, new Headers())).toBe(false);
  });
});

describe("opaque session tokens", () => {
  const PROJECT = "proj_app";

  function backend(response: Response | Error) {
    const fetchMock = vi.fn(async () => {
      if (response instanceof Error) {
        throw response;
      }
      return response;
    });
    vi.stubGlobal("fetch", fetchMock);
    return fetchMock;
  }

  /** A backend that never answers: the request ends only when its signal aborts. */
  function silentBackend() {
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

  let warn: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    clearSessionCheckCache();
    warn = vi.spyOn(console, "warn").mockImplementation(() => {});
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  describe("checkOpaqueSessionToken", () => {
    it("returns the signed-in user of a live session", async () => {
      backend(
        Response.json({
          project_id: PROJECT,
          user_id: "u1",
          expires_at: "2030-01-01T00:00:00Z",
          user: {
            identifier: "a@b.c",
            identifier_property: "email",
            display: "Ada",
          },
        }),
      );

      expect(
        await checkOpaqueSessionToken({
          token: "tok",
          issuerUrl: "http://auth.test",
          timeoutMs: 1000,
          projectId: PROJECT,
        }),
      ).toEqual({
        verdict: "live",
        session: {
          userId: "u1",
          identifier: "a@b.c",
          identifierProperty: "email",
          display: "Ada",
          expiresAt: "2030-01-01T00:00:00Z",
        },
      });
    });

    it("asks the backend for the session the cookie names, in this app's project", async () => {
      const fetchMock = backend(Response.json({ project_id: PROJECT, user_id: "u1" }));

      await checkOpaqueSessionToken({
        token: "tok",
        issuerUrl: "http://auth.test",
        timeoutMs: 1000,
        projectId: PROJECT,
      });

      expect(fetchMock).toHaveBeenCalledWith(
        "http://auth.test/api/v1/projects/proj_app/sessions/me",
        expect.objectContaining({ headers: { cookie: "__Host-zitadel_session=tok" } }),
      );
    });

    it("asks the backend at an address given with a trailing slash", async () => {
      const fetchMock = backend(Response.json({ project_id: PROJECT, user_id: "u1" }));

      await checkOpaqueSessionToken({
        token: "tok",
        issuerUrl: "http://auth.test/",
        timeoutMs: 1000,
        projectId: PROJECT,
      });

      expect(fetchMock).toHaveBeenCalledWith(
        "http://auth.test/api/v1/projects/proj_app/sessions/me",
        expect.anything(),
      );
    });

    // CreateSession sets the cookie before any factor is verified.
    it.each([[{ project_id: PROJECT }], [{ project_id: PROJECT, user_id: "" }]])(
      "reports a live session without a user (%j) as anonymous",
      async (body) => {
        backend(Response.json(body));

        expect(
          await checkOpaqueSessionToken({
            token: "tok",
            issuerUrl: "http://auth.test",
            timeoutMs: 1000,
            projectId: PROJECT,
          }),
        ).toMatchObject({ verdict: "live", session: { userId: null } });
      },
    );

    // Live in its own project, so not refused: callers keep its cookie.
    it.each([
      ["the backend refuses it", Response.json({ code: "sess.project_mismatch" }, { status: 403 })],
      [
        "a backend that predates project_id answers for it",
        Response.json({
          project_id: "proj_other",
          user_id: "u1",
          user: { identifier: "a@b.c" },
        }),
      ],
      ["the answer names no project", Response.json({ user_id: "u1" })],
    ])("reports a session of another project, when %s, as live with no user", async (_l, res) => {
      backend(res);

      expect(
        await checkOpaqueSessionToken({
          token: "tok",
          issuerUrl: "http://auth.test",
          timeoutMs: 1000,
          projectId: PROJECT,
        }),
      ).toEqual({
        verdict: "live",
        session: {
          userId: null,
          identifier: null,
          identifierProperty: null,
          display: null,
          expiresAt: null,
        },
      });
      expect(warn).not.toHaveBeenCalled();
    });

    it("reports no user, without asking the backend, when no project is configured", async () => {
      const fetchMock = backend(Response.json({ user_id: "u1" }));

      expect(
        await checkOpaqueSessionToken({
          token: "tok",
          issuerUrl: "http://auth.test",
          timeoutMs: 1000,
          projectId: "",
        }),
      ).toMatchObject({
        verdict: "live",
        session: { userId: null },
      });
      expect(fetchMock).not.toHaveBeenCalled();
    });

    it.each([
      ["a 401", new Response(null, { status: 401 })],
      [
        "a 404 for a session that is gone",
        Response.json(
          { code: "sess.not_found", message: "The session was not found" },
          { status: 404 },
        ),
      ],
    ])("reports the cookie as refused for %s", async (_label, response) => {
      backend(response);

      expect(
        await checkOpaqueSessionToken({
          token: "tok",
          issuerUrl: "http://auth.test",
          timeoutMs: 1000,
          projectId: PROJECT,
        }),
      ).toEqual({
        verdict: "refused",
      });
      expect(warn).not.toHaveBeenCalled();
    });

    // The backend answers 500, never 401, when it cannot decide, so that an
    // outage does not sign every user out.
    it.each([
      ["a 500", new Response(null, { status: 500 })],
      ["a 503", new Response(null, { status: 503 })],
      ["a 429", new Response(null, { status: 429 })],
      ["a 404 the backend did not give", new Response("Not Found", { status: 404 })],
      ["a 400 for the request itself", Response.json({ code: "req.invalid" }, { status: 400 })],
      ["a 403 for another reason", Response.json({ code: "auth.csrf_invalid" }, { status: 403 })],
      ["an unreadable body", new Response("not json", { status: 200 })],
      ["a network error", new TypeError("fetch failed")],
    ])("gives no verdict for %s", async (_label, response) => {
      backend(response);

      expect(
        await checkOpaqueSessionToken({
          token: "tok",
          issuerUrl: "http://auth.test",
          timeoutMs: 1000,
          projectId: PROJECT,
        }),
      ).toEqual({
        verdict: "undecided",
      });
    });

    it("gives no verdict when the backend does not answer in time", async () => {
      silentBackend();

      expect(
        await checkOpaqueSessionToken({
          token: "tok",
          issuerUrl: "http://auth.test",
          timeoutMs: 10,
          projectId: PROJECT,
        }),
      ).toEqual({
        verdict: "undecided",
      });
      expect(warn).toHaveBeenCalledWith(expect.stringContaining("no answer within 10 ms"));
    });

    it("logs why there is no verdict, with what made the fetch fail", async () => {
      backend(
        new TypeError("fetch failed", { cause: new Error("connect ECONNREFUSED 127.0.0.1:4000") }),
      );

      await checkOpaqueSessionToken({
        token: "tok",
        issuerUrl: "http://auth.test",
        timeoutMs: 1000,
        projectId: PROJECT,
      });

      expect(warn).toHaveBeenCalledWith(
        expect.stringContaining(
          "http://auth.test/api/v1/projects/proj_app/sessions/me (TypeError: fetch failed: connect ECONNREFUSED 127.0.0.1:4000)",
        ),
      );
    });

    it("says a backend without the operation is older than the SDK", async () => {
      backend(Response.json({ code: "req.not_found" }, { status: 404 }));

      expect(
        await checkOpaqueSessionToken({
          token: "tok",
          issuerUrl: "http://auth.test",
          timeoutMs: 1000,
          projectId: PROJECT,
        }),
      ).toEqual({
        verdict: "undecided",
      });
      expect(warn).toHaveBeenCalledWith(
        expect.stringContaining("does not serve the API under /api/v1"),
      );
    });

    it("asks a backend url given with the API prefix once", async () => {
      const fetchMock = vi.fn(async () => Response.json({ project_id: PROJECT, user_id: "u1" }));
      vi.stubGlobal("fetch", fetchMock);

      await checkOpaqueSessionToken({
        token: "tok",
        issuerUrl: "http://auth.test/api/v1/",
        timeoutMs: 1000,
        projectId: PROJECT,
      });

      expect(fetchMock).toHaveBeenCalledWith(
        `http://auth.test/api/v1/projects/${PROJECT}/sessions/me`,
        expect.anything(),
      );
    });

    it("logs the status of an answer that is no verdict", async () => {
      backend(new Response(null, { status: 502 }));

      await checkOpaqueSessionToken({
        token: "tok",
        issuerUrl: "http://auth.test",
        timeoutMs: 1000,
        projectId: PROJECT,
      });

      expect(warn).toHaveBeenCalledWith(expect.stringContaining("(HTTP 502)"));
    });

    // A session never changes its project: on localhost every request of a
    // signed-out visitor would otherwise ask about the Console's session again.
    it("asks about another project's session only once", async () => {
      const fetchMock = vi.fn(async () =>
        Response.json({ code: "sess.project_mismatch" }, { status: 403 }),
      );
      vi.stubGlobal("fetch", fetchMock);

      await checkOpaqueSessionToken({
        token: "console",
        issuerUrl: "http://auth.test",
        timeoutMs: 1000,
        projectId: PROJECT,
      });
      const again = await checkOpaqueSessionToken({
        token: "console",
        issuerUrl: "http://auth.test",
        timeoutMs: 1000,
        projectId: PROJECT,
      });

      expect(again).toMatchObject({ verdict: "live", session: { userId: null } });
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });

    it("asks again about an anonymous session of this project, whose sign-in may complete", async () => {
      const fetchMock = vi.fn(async () => Response.json({ project_id: PROJECT }));
      vi.stubGlobal("fetch", fetchMock);

      await checkOpaqueSessionToken({
        token: "anon",
        issuerUrl: "http://auth.test",
        timeoutMs: 1000,
        projectId: PROJECT,
      });
      await checkOpaqueSessionToken({
        token: "anon",
        issuerUrl: "http://auth.test",
        timeoutMs: 1000,
        projectId: PROJECT,
      });

      expect(fetchMock).toHaveBeenCalledTimes(2);
    });
  });
});

describe("jwtNamesProject", () => {
  it.each([
    [true, "names the project", "proj_app"],
    [true, "lists the project among others", ["https://api.example.com", "proj_app"]],
    [false, "names another project", "proj_other"],
    [false, "lists only other audiences", ["proj_other"]],
    [false, "is absent", undefined],
  ])("is %s when the audience %s", (expected, _label, aud) => {
    expect(jwtNamesProject({ aud }, "proj_app")).toBe(expected);
  });

  it("never matches an empty project id", () => {
    expect(jwtNamesProject({ aud: "" }, "")).toBe(false);
  });
});

describe("sessionCookieName", () => {
  it("appends the project id to the server's name where the cookie is Secure", () => {
    expect(sessionCookieName({ projectId: "proj_01K7ZD3E", secure: true })).toBe(
      "__Host-zitadel_session_proj_01K7ZD3E",
    );
  });

  it("appends the project id to the server's loopback name over loopback http", () => {
    expect(sessionCookieName({ projectId: "proj_01K7ZD3E", secure: false })).toBe(
      "zitadel_session_proj_01K7ZD3E",
    );
  });

  it("keeps the hyphens of a UUID", () => {
    expect(
      sessionCookieName({ projectId: "proj_3f2b6c1e-8a4d-4f1b-9c2e-7d5a1b0c9e8f", secure: true }),
    ).toBe("__Host-zitadel_session_proj_3f2b6c1e-8a4d-4f1b-9c2e-7d5a1b0c9e8f");
  });

  it("percent-encodes what a cookie name cannot hold", () => {
    expect(sessionCookieName({ projectId: "a b;c=ü", secure: false })).toBe(
      "zitadel_session_a%20b%3Bc%3D%C3%BC",
    );
  });
});

describe("serverSessionCookieName", () => {
  it("is the canonical name where the cookie is Secure", () => {
    expect(serverSessionCookieName({ secure: true })).toBe("__Host-zitadel_session");
    expect(serverSessionCookieName({ secure: true })).toBe(SERVER_SESSION_COOKIE);
  });

  it("drops the prefix over loopback http", () => {
    expect(serverSessionCookieName({ secure: false })).toBe("zitadel_session");
  });
});

describe("serializeSessionCookie", () => {
  it("gives the cookie the attributes the server gives its own session cookie", () => {
    expect(
      serializeSessionCookie({
        name: "__Host-zitadel_session_p",
        value: "tok",
        maxAge: 60,
        secure: true,
      }),
    ).toBe("__Host-zitadel_session_p=tok; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure");
  });

  it("keeps a cookie without a Max-Age for the browser session", () => {
    expect(
      serializeSessionCookie({
        name: "n",
        value: "v",
        maxAge: undefined,
        secure: false,
      }),
    ).toBe("n=v; Path=/; HttpOnly; SameSite=Lax");
  });
});

describe("proxySessionCookies", () => {
  const PROJECT = "proj_app";
  /** The app's own session cookie on a loopback http dev server. */
  const OWN = "zitadel_session_proj_app";
  /** The app's own session cookie over https. */
  const OWN_HTTPS = "__Host-zitadel_session_proj_app";
  /** The server's session cookie on a loopback host, where the Console keeps its own. */
  const SHARED = "zitadel_session";
  const UPSTREAM = { url: "http://auth.test", timeoutMs: 1000 };
  const HTTPS_APP = "https://app.example.com/__nextgen/flows";

  function proxied(overrides: Partial<ZitadelProxiedRequest> = {}): ZitadelProxiedRequest {
    return {
      method: "GET",
      path: "/flows",
      search: "",
      cookie: null,
      requestUrl: "http://localhost:3000/__nextgen/flows",
      ...overrides,
    };
  }

  function answer(status: number, body: unknown, setCookies: string[] = []): Response {
    const headers = new Headers({ "content-type": "application/json" });
    for (const setCookie of setCookies) {
      headers.append("set-cookie", setCookie);
    }
    return new Response(status === 204 ? null : JSON.stringify(body), { status, headers });
  }

  it("sends the project's session cookie up once, under the server's canonical name", () => {
    const cookies = proxySessionCookies(
      proxied({ cookie: `theme=dark; ${OWN}=mine; _zflow_flow_1=f` }),
      PROJECT,
      UPSTREAM,
    );

    expect(cookies.upstreamCookie).toBe("theme=dark; _zflow_flow_1=f; __Host-zitadel_session=mine");
  });

  it("sends the project's session cookie of an https app up under the same name", () => {
    const cookies = proxySessionCookies(
      proxied({ cookie: `${OWN_HTTPS}=mine`, requestUrl: HTTPS_APP }),
      PROJECT,
      UPSTREAM,
    );

    expect(cookies.upstreamCookie).toBe("__Host-zitadel_session=mine");
  });

  it.each([
    ["the server's", `${SHARED}=console; __Host-zitadel_session=console`],
    [
      "another project's",
      "zitadel_session_proj_other=other; __Host-zitadel_session_proj_other=other",
    ],
  ])("keeps %s session cookies back", (_label, sessions) => {
    const cookies = proxySessionCookies(
      proxied({ cookie: `${sessions}; _zflow_flow_1=f` }),
      PROJECT,
      UPSTREAM,
    );

    expect(cookies.upstreamCookie).toBe("_zflow_flow_1=f");
  });

  // Any sibling host can plant an unprefixed cookie, and an https app never
  // sets one.
  it("reads no unprefixed session cookie where the app is served over https", () => {
    const cookies = proxySessionCookies(
      proxied({
        method: "GET",
        path: "/projects/proj_app/sessions/me",
        search: "",
        cookie: `${OWN}=planted; ${SHARED}=planted`,
        requestUrl: HTTPS_APP,
      }),
      PROJECT,
      UPSTREAM,
    );

    expect(cookies.upstreamCookie).toBeNull();
  });

  it("sends no Cookie header when nothing is left to send", () => {
    const cookies = proxySessionCookies(
      proxied({ cookie: `${SHARED}=console` }),
      PROJECT,
      UPSTREAM,
    );

    expect(cookies.upstreamCookie).toBeNull();
  });

  const SET_BY_SERVER = [
    ["https", "__Host-zitadel_session=tok; Path=/; Max-Age=3600; HttpOnly; Secure; SameSite=Lax"],
    ["loopback http", "zitadel_session=tok; Path=/; Max-Age=3600; HttpOnly; SameSite=Lax"],
  ];

  it.each(SET_BY_SERVER)(
    "renames the server's session cookie set over %s to the app's on loopback http",
    async (_label, setCookie) => {
      const cookies = proxySessionCookies(proxied(), PROJECT, UPSTREAM);

      const { setCookies } = await cookies.toBrowser(
        answer(200, {}, [setCookie, "_zflow_flow_1=; Path=/; Max-Age=0"]),
      );

      expect(setCookies).toEqual([
        `${OWN}=tok; Path=/; Max-Age=3600; HttpOnly; SameSite=Lax`,
        "_zflow_flow_1=; Path=/; Max-Age=0",
      ]);
    },
  );

  it.each(SET_BY_SERVER)(
    "renames the server's session cookie set over %s to the app's over https",
    async (_label, setCookie) => {
      const cookies = proxySessionCookies(proxied({ requestUrl: HTTPS_APP }), PROJECT, UPSTREAM);

      const { setCookies } = await cookies.toBrowser(answer(200, {}, [setCookie]));

      expect(setCookies).toEqual([
        `${OWN_HTTPS}=tok; Path=/; Max-Age=3600; HttpOnly; SameSite=Lax; Secure`,
      ]);
    },
  );

  it("keeps the value and expiry of the server's cookie, and none of its other attributes", async () => {
    const cookies = proxySessionCookies(proxied({ requestUrl: HTTPS_APP }), PROJECT, UPSTREAM);

    const { setCookies } = await cookies.toBrowser(
      answer(200, {}, [
        "zitadel_session=tok; Domain=example.com; Path=/api; Max-Age=60; Expires=Thu, 01 Jan 1970 00:00:00 GMT; SameSite=None",
      ]),
    );

    expect(setCookies).toEqual([
      `${OWN_HTTPS}=tok; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure`,
    ]);
  });

  it("turns an Expires alone into the Max-Age it amounts to", async () => {
    const cookies = proxySessionCookies(proxied(), PROJECT, UPSTREAM);
    const expires = new Date(Date.now() + 3_600_000).toUTCString();

    const { setCookies } = await cookies.toBrowser(
      answer(200, {}, [`__Host-zitadel_session=tok; Path=/; Expires=${expires}; Secure`]),
    );

    expect(setCookies).toHaveLength(1);
    expect(setCookies[0]).toMatch(
      new RegExp(`^${OWN}=tok; Path=/; Max-Age=(3598|3599|3600); HttpOnly; SameSite=Lax$`),
    );
  });

  it.each([
    ["Max-Age", "Max-Age=0"],
    ["Expires", "Expires=Thu, 01 Jan 1970 00:00:00 GMT"],
  ])("clears the app's cookie when the server clears its own by %s", async (_label, expiry) => {
    const cookies = proxySessionCookies(proxied(), PROJECT, UPSTREAM);

    const { setCookies } = await cookies.toBrowser(
      answer(204, null, [`__Host-zitadel_session=; Path=/; ${expiry}; HttpOnly; Secure`]),
    );

    expect(setCookies).toEqual([`${OWN}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax`]);
  });

  it("passes the cookies through as they are without a project", async () => {
    const cookies = proxySessionCookies(
      proxied({ cookie: "__Host-zitadel_session=tok; a=b" }),
      undefined,
      UPSTREAM,
    );

    const { setCookies } = await cookies.toBrowser(
      answer(200, {}, ["zitadel_session=tok; Path=/"]),
    );

    expect(cookies.upstreamCookie).toBe("__Host-zitadel_session=tok; a=b");
    expect(setCookies).toEqual(["zitadel_session=tok; Path=/"]);
  });

  describe("a session kept under the server's name", () => {
    const PROBE = {
      method: "GET",
      path: "/projects/proj_app/sessions/me",
      search: "",
    };

    it.each(["/projects/proj_app/sessions/me", "/api/v1/projects/proj_app/sessions/me"])(
      "goes up to the session probe of this project at %s",
      (path) => {
        const cookies = proxySessionCookies(
          proxied({
            ...PROBE,
            path,
            cookie: `${SHARED}=old`,
          }),
          PROJECT,
          UPSTREAM,
        );

        expect(cookies.upstreamCookie).toBe("__Host-zitadel_session=old");
      },
    );

    it("is copied to the project's cookie when the probe under the API prefix signs its user in", async () => {
      const expiresAt = new Date(Date.now() + 3_600_000).toISOString();
      const cookies = proxySessionCookies(
        proxied({
          ...PROBE,
          path: "/api/v1/projects/proj_app/sessions/me",
          cookie: `${SHARED}=old`,
        }),
        PROJECT,
        UPSTREAM,
      );

      const { setCookies } = await cookies.toBrowser(
        answer(200, {
          project_id: PROJECT,
          user_id: "u1",
          expires_at: expiresAt,
        }),
      );

      expect(setCookies).toHaveLength(1);
      expect(setCookies[0]).toMatch(
        new RegExp(`^${OWN}=old; Path=/; Max-Age=(3599|3600); HttpOnly; SameSite=Lax$`),
      );
    });

    it.each([
      [
        "DELETE /projects/proj_app/sessions/me",
        {
          method: "DELETE",
          path: "/projects/proj_app/sessions/me",
          search: PROBE.search,
        },
      ],
      [
        "DELETE /api/v1/projects/proj_app/sessions/me",
        {
          method: "DELETE",
          path: "/api/v1/projects/proj_app/sessions/me",
          search: PROBE.search,
        },
      ],
      [
        "the probe without a project",
        {
          method: "GET",
          path: "/sessions/me",
          search: "",
        },
      ],
      [
        "the probe of another project",
        {
          method: "GET",
          path: "/projects/proj_other/sessions/me",
          search: "",
        },
      ],
      [
        "GET /projects/proj_app/sessions/me/csrf",
        {
          method: "GET",
          path: "/projects/proj_app/sessions/me/csrf",
          search: "",
        },
      ],
      [
        "GET /users/me",
        {
          method: "GET",
          path: "/users/me",
          search: "",
        },
      ],
      [
        "the probe under a doubled prefix",
        {
          method: "GET",
          path: "/api/v1/api/v1/projects/proj_app/sessions/me",
          search: PROBE.search,
        },
      ],
      [
        "the probe under another prefix",
        {
          method: "GET",
          path: "/api/v2/projects/proj_app/sessions/me",
          search: PROBE.search,
        },
      ],
    ])("stays back from %s", (_label, request) => {
      const cookies = proxySessionCookies(
        proxied({ ...request, cookie: `${SHARED}=old` }),
        PROJECT,
        UPSTREAM,
      );

      expect(cookies.upstreamCookie).toBeNull();
    });

    it("stays back when the project's own cookie is there", () => {
      const cookies = proxySessionCookies(
        proxied({ ...PROBE, cookie: `${SHARED}=old; ${OWN}=mine` }),
        PROJECT,
        UPSTREAM,
      );

      expect(cookies.upstreamCookie).toBe("__Host-zitadel_session=mine");
    });

    it("is copied to the project's cookie when the probe signs its user in", async () => {
      const expiresAt = new Date(Date.now() + 3_600_000).toISOString();
      const body = {
        project_id: PROJECT,
        user_id: "u1",
        expires_at: expiresAt,
      };
      const cookies = proxySessionCookies(
        proxied({ ...PROBE, cookie: `${SHARED}=old` }),
        PROJECT,
        UPSTREAM,
      );

      const forBrowser = await cookies.toBrowser(answer(200, body));

      // The server's cookie keeps it: the Console may share the project.
      expect(forBrowser.setCookies).toHaveLength(1);
      expect(forBrowser.setCookies[0]).toMatch(
        new RegExp(`^${OWN}=old; Path=/; Max-Age=(3599|3600); HttpOnly; SameSite=Lax$`),
      );
      expect(JSON.parse(String(forBrowser.body))).toEqual(body);
    });

    it.each([
      ["another project's session", 403, { code: "sess.project_mismatch" }],
      ["an anonymous session", 200, { project_id: PROJECT }],
      ["an answer for another project", 200, { project_id: "proj_other", user_id: "u1" }],
      ["a dead session", 401, { code: "auth.unauthorized" }],
    ])("stays where it is when the probe finds %s", async (_label, status, body) => {
      const cookies = proxySessionCookies(
        proxied({ ...PROBE, cookie: `${SHARED}=old` }),
        PROJECT,
        UPSTREAM,
      );

      const forBrowser = await cookies.toBrowser(answer(status, body));

      expect(forBrowser.setCookies).toEqual([]);
    });

    it("is copied with Secure where the app is served over https", async () => {
      const cookies = proxySessionCookies(
        proxied({
          ...PROBE,
          cookie: "__Host-zitadel_session=old",
          requestUrl: "https://app.example.com/__nextgen/projects/proj_app/sessions/me",
        }),
        PROJECT,
        UPSTREAM,
      );

      const { setCookies } = await cookies.toBrowser(
        answer(200, { project_id: PROJECT, user_id: "u1" }),
      );

      expect(cookies.upstreamCookie).toBe("__Host-zitadel_session=old");
      expect(setCookies[0]).toBe(`${OWN_HTTPS}=old; Path=/; HttpOnly; SameSite=Lax; Secure`);
    });

    it("is copied with Secure behind a TLS proxy that talks to the app over loopback", async () => {
      const cookies = proxySessionCookies(
        proxied({
          ...PROBE,
          cookie: "__Host-zitadel_session=old",
          requestUrl: "http://127.0.0.1:3000/__nextgen/projects/proj_app/sessions/me",
          forwardedProto: "https",
          forwardedHost: "app.example.com",
        }),
        PROJECT,
        UPSTREAM,
      );

      const { setCookies } = await cookies.toBrowser(
        answer(200, { project_id: PROJECT, user_id: "u1" }),
      );

      expect(setCookies[0]).toBe(`${OWN_HTTPS}=old; Path=/; HttpOnly; SameSite=Lax; Secure`);
    });
  });

  // Left in place, a session kept under the server's name signs its user back
  // in once the app's own cookie is gone: after a sign-out, or once a newer
  // session the app signed in expires.
  describe("a session kept under the server's name, when the app signs a user in or out", () => {
    const SIGN_OUT = {
      method: "DELETE",
      path: "/projects/proj_app/sessions/me",
      search: "",
    };
    const SIGN_IN = {
      method: "POST",
      path: "/projects/proj_app/sessions/exchange",
      search: "",
    };
    /** The server's answer to a sign-out, which clears its cookie. */
    const SERVER_CLEARED =
      "__Host-zitadel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax";
    /** What clears the app's own session cookie. */
    const CLEARED_OWN = `${OWN}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax`;
    /** What clears the session kept under the server's name. */
    const CLEARED_SHARED = `${SHARED}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax`;
    const CSRF_TOKEN = "csrf-of-earlier";

    /**
     * Answers the proxy's own calls: the session check with `check`, the CSRF
     * token read with `csrf`, a revoke with `revoke`.
     */
    function server(
      check: () => Response,
      csrf: () => Response = () => Response.json({ csrf_token: CSRF_TOKEN }),
      revoke: () => Response = () => new Response(null, { status: 204 }),
    ) {
      const fetchMock = vi.fn(async (url: string | URL, init?: RequestInit) => {
        if (init?.method === "DELETE") {
          return revoke();
        }
        return new URL(url).pathname === "/api/v1/projects/proj_app/sessions/me/csrf"
          ? csrf()
          : check();
      });
      vi.stubGlobal("fetch", fetchMock);
      return fetchMock;
    }

    afterEach(() => {
      vi.unstubAllGlobals();
    });

    it("ends and clears a second session of this project on sign-out", async () => {
      const fetchMock = server(() => Response.json({ project_id: PROJECT, user_id: "earlier" }));
      const cookies = proxySessionCookies(
        proxied({ ...SIGN_OUT, cookie: `${OWN}=current; ${SHARED}=earlier` }),
        PROJECT,
        UPSTREAM,
      );

      const { setCookies } = await cookies.toBrowser(answer(204, null, [SERVER_CLEARED]));

      expect(cookies.upstreamCookie).toBe("__Host-zitadel_session=current");
      expect(setCookies).toEqual([CLEARED_OWN, CLEARED_SHARED]);
      expect(fetchMock).toHaveBeenCalledWith(
        `http://auth.test/api/v1/projects/${PROJECT}/sessions/me`,
        expect.objectContaining({
          method: "GET",
          headers: { cookie: "__Host-zitadel_session=earlier" },
        }),
      );
      expect(fetchMock).toHaveBeenCalledWith(
        "http://auth.test/api/v1/projects/proj_app/sessions/me",
        expect.objectContaining({
          method: "DELETE",
          headers: expect.objectContaining({ cookie: "__Host-zitadel_session=earlier" }),
        }),
      );
    });

    it("ends and clears a second session of this project on sign-out over https", async () => {
      server(() => Response.json({ project_id: PROJECT, user_id: "earlier" }));
      const cookies = proxySessionCookies(
        proxied({
          ...SIGN_OUT,
          cookie: `${OWN_HTTPS}=current; __Host-zitadel_session=earlier`,
          requestUrl: "https://app.example.com/__nextgen/projects/proj_app/sessions/me",
        }),
        PROJECT,
        UPSTREAM,
      );

      const { setCookies } = await cookies.toBrowser(answer(204, null, [SERVER_CLEARED]));

      expect(cookies.upstreamCookie).toBe("__Host-zitadel_session=current");
      expect(setCookies).toEqual([
        `${OWN_HTTPS}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure`,
        "__Host-zitadel_session=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure",
      ]);
    });

    // The server refuses a sign-out without the session's token (ADR 053 §5).
    it("ends the second session with the CSRF token the server gives for it", async () => {
      const fetchMock = server(() => Response.json({ project_id: PROJECT, user_id: "earlier" }));
      const cookies = proxySessionCookies(
        proxied({ ...SIGN_OUT, cookie: `${OWN}=current; ${SHARED}=earlier` }),
        PROJECT,
        UPSTREAM,
      );

      await cookies.toBrowser(answer(204, null, [SERVER_CLEARED]));

      expect(fetchMock).toHaveBeenNthCalledWith(
        2,
        `http://auth.test/api/v1/projects/${PROJECT}/sessions/me/csrf`,
        expect.objectContaining({
          method: "GET",
          headers: { cookie: "__Host-zitadel_session=earlier" },
        }),
      );
      expect(fetchMock).toHaveBeenNthCalledWith(
        3,
        "http://auth.test/api/v1/projects/proj_app/sessions/me",
        expect.objectContaining({
          method: "DELETE",
          headers: { cookie: "__Host-zitadel_session=earlier", "X-Zitadel-CSRF": CSRF_TOKEN },
        }),
      );
    });

    it.each([
      ["the token read is refused", () => new Response(null, { status: 401 }), undefined],
      [
        "the token read gets no answer",
        () => {
          throw new TypeError("fetch failed");
        },
        undefined,
      ],
      [
        "the revoke is refused",
        undefined,
        () => Response.json({ code: "auth.csrf_invalid" }, { status: 403 }),
      ],
    ])("clears the second session's cookie even when %s", async (_label, csrf, revoke) => {
      server(() => Response.json({ project_id: PROJECT, user_id: "earlier" }), csrf, revoke);
      const cookies = proxySessionCookies(
        proxied({ ...SIGN_OUT, cookie: `${OWN}=current; ${SHARED}=earlier` }),
        PROJECT,
        UPSTREAM,
      );

      const { setCookies } = await cookies.toBrowser(answer(204, null, [SERVER_CLEARED]));

      expect(setCookies).toContain(CLEARED_SHARED);
    });

    it("asks for and ends the second session at an address given with a trailing slash", async () => {
      const fetchMock = server(() => Response.json({ project_id: PROJECT, user_id: "earlier" }));
      const cookies = proxySessionCookies(
        proxied({ ...SIGN_OUT, cookie: `${OWN}=current; ${SHARED}=earlier` }),
        PROJECT,
        { ...UPSTREAM, url: "http://auth.test/" },
      );

      await cookies.toBrowser(answer(204, null, [SERVER_CLEARED]));

      expect(fetchMock.mock.calls.map(([url, init]) => [String(url), init?.method])).toEqual([
        [`http://auth.test/api/v1/projects/${PROJECT}/sessions/me`, "GET"],
        [`http://auth.test/api/v1/projects/${PROJECT}/sessions/me/csrf`, "GET"],
        ["http://auth.test/api/v1/projects/proj_app/sessions/me", "DELETE"],
      ]);
    });

    it.each([
      [
        "sign-out",
        { ...SIGN_OUT, path: "/api/v1/projects/proj_app/sessions/me" },
        answer(204, null, [SERVER_CLEARED]),
      ],
      [
        "sign-in",
        { ...SIGN_IN, path: "/api/v1/projects/proj_app/sessions/exchange" },
        answer(200, {}, [
          "__Host-zitadel_session=new; Path=/; Max-Age=3600; HttpOnly; Secure; SameSite=Lax",
        ]),
      ],
    ])(
      "clears a second session of this project on %s under the API prefix",
      async (_label, request, response) => {
        server(() => Response.json({ project_id: PROJECT, user_id: "earlier" }));
        const cookies = proxySessionCookies(
          proxied({ ...request, cookie: `${OWN}=current; ${SHARED}=earlier` }),
          PROJECT,
          UPSTREAM,
        );

        const { setCookies } = await cookies.toBrowser(response);

        expect(setCookies).toContain(CLEARED_SHARED);
      },
    );

    it("clears a session of this project on sign-in without ending it", async () => {
      const fetchMock = server(() => Response.json({ project_id: PROJECT, user_id: "earlier" }));
      const cookies = proxySessionCookies(
        proxied({ ...SIGN_IN, cookie: `${SHARED}=earlier` }),
        PROJECT,
        UPSTREAM,
      );

      const { setCookies } = await cookies.toBrowser(
        answer(200, {}, [
          "__Host-zitadel_session=new; Path=/; Max-Age=3600; HttpOnly; Secure; SameSite=Lax",
        ]),
      );

      expect(setCookies).toEqual([
        `${OWN}=new; Path=/; Max-Age=3600; HttpOnly; SameSite=Lax`,
        CLEARED_SHARED,
      ]);
      expect(fetchMock).not.toHaveBeenCalledWith(
        expect.anything(),
        expect.objectContaining({ method: "DELETE" }),
      );
    });

    it.each([
      ["sign-out", SIGN_OUT, answer(204, null, [SERVER_CLEARED])],
      ["sign-in", SIGN_IN, answer(200, {}, ["zitadel_session=new; Path=/; HttpOnly"])],
    ])(
      "leaves the Console's session of another project alone on %s",
      async (_label, request, response) => {
        const fetchMock = server(() =>
          Response.json({ code: "sess.project_mismatch" }, { status: 403 }),
        );
        const cookies = proxySessionCookies(
          proxied({ ...request, cookie: `${OWN}=current; ${SHARED}=console` }),
          PROJECT,
          UPSTREAM,
        );

        const { setCookies } = await cookies.toBrowser(response);

        expect(setCookies).not.toContain(CLEARED_SHARED);
        expect(fetchMock).not.toHaveBeenCalledWith(
          expect.anything(),
          expect.objectContaining({ method: "DELETE" }),
        );
      },
    );

    it.each([
      ["a refused session", () => new Response(null, { status: 401 }), true],
      [
        "a session that is gone",
        () => Response.json({ code: "sess.not_found" }, { status: 404 }),
        true,
      ],
      ["no verdict", () => new Response(null, { status: 503 }), false],
    ])("clears %s only when the server says it is dead", async (_label, check, cleared) => {
      server(check);
      const cookies = proxySessionCookies(
        proxied({ ...SIGN_OUT, cookie: `${OWN}=current; ${SHARED}=earlier` }),
        PROJECT,
        UPSTREAM,
      );

      const { setCookies } = await cookies.toBrowser(answer(204, null, [SERVER_CLEARED]));

      expect(setCookies.includes(CLEARED_SHARED)).toBe(cleared);
    });

    it("ends a session the app holds only under the server's name on sign-out", async () => {
      const fetchMock = server(() => Response.json({ project_id: PROJECT, user_id: "earlier" }));
      const cookies = proxySessionCookies(
        proxied({ ...SIGN_OUT, cookie: `${SHARED}=earlier` }),
        PROJECT,
        UPSTREAM,
      );

      // Nothing went up: the server's answer names no session.
      const { setCookies } = await cookies.toBrowser(answer(401, { code: "auth.unauthorized" }));

      expect(cookies.upstreamCookie).toBeNull();
      expect(setCookies).toEqual([CLEARED_SHARED]);
      expect(fetchMock).toHaveBeenCalledWith(
        "http://auth.test/api/v1/projects/proj_app/sessions/me",
        expect.objectContaining({ method: "DELETE" }),
      );
    });

    // ADR 083: the session of an old cookie is neither asked about nor ended,
    // and the cookie is not touched.
    it.each([
      ["sign-out", SIGN_OUT, answer(204, null, [SERVER_CLEARED])],
      ["sign-in", SIGN_IN, answer(200, {}, ["zitadel_session=new; Path=/; HttpOnly"])],
    ])("leaves a session under an old name alone on %s", async (_label, request, response) => {
      const fetchMock = server(() => Response.json({ project_id: PROJECT, user_id: "earlier" }));
      const cookies = proxySessionCookies(
        proxied({ ...request, cookie: `${OWN}=current; __nextgen_session=earlier` }),
        PROJECT,
        UPSTREAM,
      );

      const { setCookies } = await cookies.toBrowser(response);

      expect(setCookies.filter((setCookie) => setCookie.startsWith("__nextgen_session"))).toEqual(
        [],
      );
      expect(fetchMock).not.toHaveBeenCalled();
    });

    it("touches nothing when the sign-in fails", async () => {
      const fetchMock = server(() => Response.json({ project_id: PROJECT, user_id: "earlier" }));
      const cookies = proxySessionCookies(
        proxied({ ...SIGN_IN, cookie: `${SHARED}=earlier` }),
        PROJECT,
        UPSTREAM,
      );

      const { setCookies } = await cookies.toBrowser(answer(400, { code: "req.invalid" }));

      expect(setCookies).toEqual([]);
      expect(fetchMock).not.toHaveBeenCalled();
    });
  });
});

describe("resolveSession", () => {
  const PROJECT = "proj_app";
  /** The app's own session cookie on a loopback http dev server. */
  const OWN = "zitadel_session_proj_app";
  /** The app's own session cookie over https. */
  const OWN_HTTPS = "__Host-zitadel_session_proj_app";
  /** The server's session cookie on a loopback host, where the Console keeps its own. */
  const SHARED = "zitadel_session";
  const OPTIONS: ZitadelResolveSessionOptions = {
    url: "http://auth.test",
    projectId: PROJECT,
    allowedAlgorithms: ["RS256"],
    clockSkewMs: 0,
    audience: undefined,
    allowedTokenTypes: ["JWT"],
    jwksTimeoutMs: 1000,
    opaqueTokenTimeoutMs: 1000,
  };
  const SIGNED_OUT = { isAuthenticated: false, session: null };
  /** What clears the project's own session cookie. */
  const CLEARED = {
    name: OWN,
    value: "",
    maxAge: 0,
    secure: false,
  };

  function request(
    cookies: Record<string, string>,
    bearer: string | null = null,
    requestUrl = "http://localhost:3000/",
  ) {
    return {
      bearer,
      cookie: (name: string) => cookies[name],
      requestUrl,
    };
  }

  function backend(response: () => Response | Promise<Response>) {
    const fetchMock = vi.fn(async () => response());
    vi.stubGlobal("fetch", fetchMock);
    return fetchMock;
  }

  beforeEach(() => {
    clearSessionCheckCache();
    vi.spyOn(console, "warn").mockImplementation(() => {});
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    clearJwksCache();
  });

  it.each([
    [
      "an opaque session of this project",
      () => Response.json({ project_id: PROJECT, user_id: "u1" }),
      {
        signedIn: true,
        cookies: [],
        undecided: false,
      },
    ],
    [
      "an anonymous opaque session",
      () => Response.json({ project_id: PROJECT }),
      {
        signedIn: false,
        cookies: [],
        undecided: false,
      },
    ],
    [
      "another project's opaque session",
      () => Response.json({ code: "sess.project_mismatch" }, { status: 403 }),
      {
        signedIn: false,
        cookies: [],
        undecided: false,
      },
    ],
    [
      "a refused opaque session",
      () => new Response(null, { status: 401 }),
      {
        signedIn: false,
        cookies: [CLEARED],
        undecided: false,
      },
    ],
    [
      "an opaque session that is gone",
      () => Response.json({ code: "sess.not_found" }, { status: 404 }),
      {
        signedIn: false,
        cookies: [CLEARED],
        undecided: false,
      },
    ],
    [
      "a session behind a backend that is down",
      () => new Response(null, { status: 503 }),
      {
        signedIn: false,
        cookies: [],
        undecided: true,
      },
    ],
    [
      "a session behind a backend that cannot be reached",
      () => Promise.reject(new TypeError("fetch failed")),
      {
        signedIn: false,
        cookies: [],
        undecided: true,
      },
    ],
  ])("judges a cookie holding %s", async (_label, sessionsMe, expected) => {
    backend(sessionsMe);

    const { auth, cookies, undecided } = await resolveSession(
      request({ [OWN]: "opaque-token" }),
      OPTIONS,
    );

    expect({
      signedIn: auth.isAuthenticated,
      cookies,
      undecided,
    }).toEqual(expected);
  });

  it("reads the project's own cookie before the server's", async () => {
    const fetchMock = backend(() => Response.json({ project_id: PROJECT, user_id: "u1" }));

    const resolved = await resolveSession(request({ [OWN]: "mine", [SHARED]: "console" }), OPTIONS);

    expect(resolved.auth).toMatchObject({ isAuthenticated: true, session: { token: "mine" } });
    expect(resolved.cookies).toEqual([]);
    expect(fetchMock).toHaveBeenCalledWith(
      expect.any(String),
      expect.objectContaining({ headers: { cookie: "__Host-zitadel_session=mine" } }),
    );
  });

  // The server's cookie keeps it: on a server without platform bootstrap the
  // Console signs in to the app's project, and clearing it would sign the
  // Console out. The proxy retires it at the next sign-in or sign-out.
  it("copies this project's session out of the server's cookie", async () => {
    const expiresAt = new Date(Date.now() + 600_000).toISOString();
    backend(() =>
      Response.json({
        project_id: PROJECT,
        user_id: "u1",
        expires_at: expiresAt,
      }),
    );

    const resolved = await resolveSession(request({ [SHARED]: "old" }), OPTIONS);

    expect(resolved.auth.isAuthenticated).toBe(true);
    expect(resolved.cookies).toEqual([
      {
        name: OWN,
        value: "old",
        maxAge: expect.any(Number),
        secure: false,
      },
    ]);
    expect(resolved.cookies[0]?.maxAge).toBeGreaterThan(590);
  });

  it("copies with Secure behind a TLS proxy that talks to the app over loopback", async () => {
    backend(() => Response.json({ project_id: PROJECT, user_id: "u1" }));

    const resolved = await resolveSession(
      {
        ...request({ [SERVER_SESSION_COOKIE]: "old" }, null, "http://127.0.0.1:3000/"),
        forwardedProto: "https, http",
        forwardedHost: "app.example.com",
      },
      OPTIONS,
    );

    expect(resolved.cookies).toEqual([
      {
        name: OWN_HTTPS,
        value: "old",
        maxAge: undefined,
        secure: true,
      },
    ]);
  });

  it("leaves another project's session in the server's cookie", async () => {
    backend(() => Response.json({ code: "sess.project_mismatch" }, { status: 403 }));

    const resolved = await resolveSession(request({ [SHARED]: "console" }), OPTIONS);

    expect(resolved).toEqual({
      auth: SIGNED_OUT,
      undecided: false,
      cookies: [],
    });
  });

  it.each([
    [
      "the project's own cookie",
      {
        [OWN]: "dead",
        [SHARED]: "console",
        zitadel_session_proj_other: "x",
      },
      OWN,
    ],
    ["the server's cookie", { [SHARED]: "dead", zitadel_session_proj_other: "x" }, SHARED],
  ])("clears only %s when it holds a dead session", async (_label, cookies, cleared) => {
    backend(() => new Response(null, { status: 401 }));

    const resolved = await resolveSession(request(cookies), OPTIONS);

    expect(resolved.cookies).toEqual([
      {
        name: cleared,
        value: "",
        maxAge: 0,
        secure: false,
      },
    ]);
  });

  it("ignores another app's session cookie", async () => {
    const fetchMock = backend(() => Response.json({}));

    const resolved = await resolveSession(
      request({
        zitadel_session_proj_other: "other",
        "__Host-zitadel_session_proj_other": "other",
      }),
      OPTIONS,
    );

    expect(resolved).toEqual({
      auth: SIGNED_OUT,
      undecided: false,
      cookies: [],
    });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  // Any sibling host can plant an unprefixed cookie, and an https app never
  // sets one.
  it("reads no unprefixed session cookie where the app is served over https", async () => {
    const fetchMock = backend(() => Response.json({ project_id: PROJECT, user_id: "u1" }));

    const resolved = await resolveSession(
      request({ [OWN]: "planted", [SHARED]: "planted" }, null, "https://app.example.com/"),
      OPTIONS,
    );

    expect(resolved).toEqual({
      auth: SIGNED_OUT,
      undecided: false,
      cookies: [],
    });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("reads the project's own cookie under the prefixed name over https", async () => {
    backend(() => Response.json({ project_id: PROJECT, user_id: "u1" }));

    const resolved = await resolveSession(
      request({ [OWN_HTTPS]: "mine" }, null, "https://app.example.com/"),
      OPTIONS,
    );

    expect(resolved.auth).toMatchObject({ isAuthenticated: true, session: { token: "mine" } });
  });

  // ADR 083: an old session cookie is no credential and no source of one.
  it("neither reads nor copies a session cookie from before ADR 083", async () => {
    const fetchMock = backend(() => Response.json({ project_id: PROJECT, user_id: "u1" }));

    const resolved = await resolveSession(
      request({ __nextgen_session: "old", __nextgen_session_proj_app: "old" }),
      OPTIONS,
    );

    expect(resolved).toEqual({
      auth: SIGNED_OUT,
      undecided: false,
      cookies: [],
    });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("clears with Secure where the app is served over https", async () => {
    backend(() => new Response(null, { status: 401 }));

    const resolved = await resolveSession(
      request({ [OWN_HTTPS]: "dead" }, null, "https://app.example.com/"),
      OPTIONS,
    );

    expect(resolved.cookies).toEqual([
      {
        name: OWN_HTTPS,
        value: "",
        maxAge: 0,
        secure: true,
      },
    ]);
  });

  it("signs in no one, and touches no cookie, without a project", async () => {
    const fetchMock = backend(() => Response.json({ project_id: PROJECT, user_id: "u1" }));
    vi.spyOn(console, "error").mockImplementation(() => {});

    const resolved = await resolveSession(request({ [OWN]: "x", [SHARED]: "y" }), {
      ...OPTIONS,
      projectId: undefined,
    });

    expect(resolved).toEqual({
      auth: SIGNED_OUT,
      undecided: false,
      cookies: [],
    });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it.each([
    ["the project's own cookie", { [OWN]: "opaque-token" }],
    ["the server's cookie", { [SHARED]: "opaque-token" }],
  ])("hands an opaque session in %s on unchecked when told to", async (_label, cookies) => {
    const fetchMock = backend(() => new Response(null, { status: 401 }));

    const resolved = await resolveSession(request(cookies), {
      ...OPTIONS,
      checkOpaqueSession: false,
    });

    expect(resolved).toEqual({
      auth: SIGNED_OUT,
      undecided: false,
      cookies: [],
      unchecked: "opaque-token",
    });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  describe("with JWTs", () => {
    const { privateKey, publicKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
    const jwk = {
      ...(publicKey.export({ format: "jwk" }) as Record<string, unknown>),
      kid: "k1",
      alg: "RS256",
      use: "sig",
    };

    function jwt(claims: Record<string, unknown> = {}): string {
      const part = (value: unknown) => Buffer.from(JSON.stringify(value)).toString("base64url");
      const signing = `${part({
        alg: "RS256",
        typ: "JWT",
        kid: "k1",
      })}.${part({
        iss: OPTIONS.url,
        sub: "u1",
        aud: PROJECT,
        exp: Math.floor(Date.now() / 1000) + 600,
        ...claims,
      })}`;
      return `${signing}.${createSign("SHA256").update(signing).sign(privateKey).toString("base64url")}`;
    }

    /** Serves the JWKS, and answers `GET /projects/proj_app/sessions/me` with `sessionsMe`. */
    function keysAnd(sessionsMe: () => Response = () => new Response(null, { status: 500 })) {
      const fetchMock = vi.fn(async (url: string | URL) =>
        String(url).endsWith("/auth/keys") ? Response.json({ keys: [jwk] }) : sessionsMe(),
      );
      vi.stubGlobal("fetch", fetchMock);
      return fetchMock;
    }

    it.each([
      ["a JWT of this project", {}, { signedIn: true, cookies: [] }],
      ["a JWT of another project", { aud: "proj_other" }, { signedIn: false, cookies: [] }],
      [
        "a JWT of this project without a user",
        { sub: undefined },
        { signedIn: false, cookies: [CLEARED] },
      ],
      ["an expired JWT", { exp: 1 }, { signedIn: false, cookies: [CLEARED] }],
    ])("judges a cookie holding %s", async (_label, claims, expected) => {
      keysAnd();

      const { auth, cookies, undecided } = await resolveSession(
        request({ [OWN]: jwt(claims) }),
        OPTIONS,
      );

      expect({
        signedIn: auth.isAuthenticated,
        cookies,
        undecided,
      }).toEqual({
        ...expected,
        undecided: false,
      });
    });

    // Judging a JWT takes no call to the backend, so it is judged either way.
    it.each([
      ["a JWT of this project", {}, { signedIn: true, cookies: [] }],
      ["an expired JWT", { exp: 1 }, { signedIn: false, cookies: [CLEARED] }],
    ])(
      "judges a cookie holding %s when told not to check an opaque one",
      async (_label, claims, expected) => {
        keysAnd();

        const { auth, cookies, unchecked } = await resolveSession(request({ [OWN]: jwt(claims) }), {
          ...OPTIONS,
          checkOpaqueSession: false,
        });

        expect({
          signedIn: auth.isAuthenticated,
          cookies,
          unchecked,
        }).toEqual({
          ...expected,
          unchecked: undefined,
        });
      },
    );

    it("copies a JWT of this project out of the server's cookie, for as long as it lives", async () => {
      backend(() => Response.json({ keys: [jwk] }));
      const token = jwt();

      const resolved = await resolveSession(request({ [SHARED]: token }), OPTIONS);

      expect(resolved.auth).toMatchObject({ isAuthenticated: true, session: { token } });
      expect(resolved.cookies).toHaveLength(1);
      expect(resolved.cookies[0]).toMatchObject({ name: OWN, value: token });
      expect(resolved.cookies[0]?.maxAge).toBeGreaterThan(590);
    });

    // A Bearer token and the cookie are separate credentials: a Bearer token that
    // is not this app's leaves the cookie to be judged on its own.
    it.each([
      ["of another project", jwt({ sub: "bearer-user", aud: "proj_other" })],
      ["without a user", jwt({ sub: undefined })],
      ["that fails verification", `${jwt({ sub: "bearer-user" }).slice(0, -4)}AAAA`],
      ["that is no JWT", "opaque-bearer"],
    ])("judges the cookie on its own behind a Bearer token %s", async (_label, bearer) => {
      const fetchMock = keysAnd(() =>
        Response.json({ project_id: PROJECT, user_id: "cookie-user" }),
      );

      const resolved = await resolveSession(request({ [OWN]: "opaque-token" }, bearer), OPTIONS);

      expect(resolved).toMatchObject({
        auth: { isAuthenticated: true, session: { userId: "cookie-user", token: "opaque-token" } },
        undecided: false,
        cookies: [],
      });
      expect(fetchMock).toHaveBeenCalledWith(
        `${OPTIONS.url}/api/v1/projects/${PROJECT}/sessions/me`,
        expect.anything(),
      );
    });

    it("judges a JWT cookie on its own behind a Bearer token that signs no one in", async () => {
      keysAnd();
      const token = jwt();

      const resolved = await resolveSession(
        request({ [OWN]: token }, jwt({ aud: "proj_other" })),
        OPTIONS,
      );

      expect(resolved).toMatchObject({
        auth: { isAuthenticated: true, session: { token } },
        undecided: false,
        cookies: [],
      });
    });

    it("keeps a dead cookie it never judged behind a Bearer token that signs in", async () => {
      const fetchMock = keysAnd(() => new Response(null, { status: 401 }));
      const bearer = jwt({ sub: "bearer-user" });

      const resolved = await resolveSession(request({ [OWN]: "opaque-token" }, bearer), OPTIONS);

      expect(resolved).toMatchObject({
        auth: { isAuthenticated: true, session: { userId: "bearer-user", token: bearer } },
        undecided: false,
        cookies: [],
      });
      expect(fetchMock).not.toHaveBeenCalledWith(
        expect.stringContaining("/projects/proj_app/sessions/me"),
        expect.anything(),
      );
    });
  });
});

describe("the middleware module's imports", () => {
  it("takes nothing from @zitadel/api but its dependency-free base-url and localpath modules", () => {
    const source = readFileSync(new URL("../middleware.ts", import.meta.url), "utf8");
    const specifiers = [...source.matchAll(/from "(@zitadel\/api[^"]*)"/g)].map((match) => {
      return match[1];
    });

    expect(specifiers).toEqual(["@zitadel/api/runtime/base-url", "@zitadel/api/runtime/localpath"]);
  });

  it("does not import the config module, which loads the generated API client", () => {
    const source = readFileSync(new URL("../middleware.ts", import.meta.url), "utf8");

    expect(source).not.toContain('from "./config.js"');
  });
});

describe("assertSignInOptions", () => {
  it.each([
    ["no options", undefined],
    ["empty options", {}],
    [
      "acceptable options",
      { accountName: "ada@example.com", flowPurpose: "register", teamId: "t" },
    ],
  ])("accepts %s", (_name, options) => {
    expect(() => assertSignInOptions(options as never)).not.toThrow();
  });

  it.each([
    ["a flowPurpose that is not a purpose", { flowPurpose: "foo" }],
    ["an accountName with a control character", { accountName: "ada\n@example.com" }],
    ["a teamId with a control character", { teamId: "team\n1" }],
  ])("refuses %s without echoing the value", (_name, options) => {
    let thrown: unknown;
    try {
      assertSignInOptions(options as never);
    } catch (error) {
      thrown = error;
    }

    expect(thrown).toMatchObject({ code: "E_ZITADEL_NAVIGATION_REFUSED" });
    expect(String((thrown as Error).message)).not.toContain("example.com");
  });
});

describe("assertLoginPath", () => {
  it.each(LOCAL_PATHS)("accepts the shared safe path for %s", (_name, value) => {
    expect(() => assertLoginPath(value)).not.toThrow();
  });

  it.each(HOSTILE_PATHS)("refuses the shared hostile value for %s", (_name, value) => {
    expect(() => assertLoginPath(value)).toThrow(/loginPath must be a relative path/);
  });

  it.each(DOT_SEGMENT_PATHS)("refuses %s, which needs no origin to judge", (_name, value) => {
    expect(() => assertLoginPath(value)).toThrow(/loginPath must be a relative path/);
  });

  it.each(["/login", "/app/login", "/login?theme=dark"])("accepts %s", (loginPath) => {
    expect(() => assertLoginPath(loginPath)).not.toThrow();
  });

  it.each([
    "https://evil.com/phish",
    "//evil.com",
    "login",
    "",
    "/\\evil.com",
    "/\t/evil.com",
    "/\n/evil.com",
    "/login\u0000",
    "/.//evil.com",
    "/a/..//evil.com",
  ])("refuses %s", (loginPath) => {
    expect(() => assertLoginPath(loginPath)).toThrow(/loginPath must be a relative path/);
  });
});

describe("decideEnsureAuthenticated", () => {
  const signedIn = {
    isAuthenticated: true,
    session: {
      userId: "u1",
      identifier: null,
      identifierProperty: null,
      display: null,
      token: "t",
    },
  } as const;
  const signedOut = { isAuthenticated: false, session: null } as const;

  it("returns the state of a signed-in visitor", () => {
    expect(decideEnsureAuthenticated({ auth: signedIn, url: `${APP}/reports` })).toEqual({
      action: "open",
      auth: signedIn,
    });
  });

  it("redirects a signed-out visitor to the login path with next", () => {
    expect(decideEnsureAuthenticated({ auth: signedOut, url: `${APP}/reports?tab=open` })).toEqual({
      action: "redirect",
      to: "/login?next=%2Freports%3Ftab%3Dopen",
    });
  });

  it("keeps the fragment of the loginPath", () => {
    expect(
      decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/reports` },
        { loginPath: "/login#sso" },
      ),
    ).toEqual({ action: "redirect", to: "/login?next=%2Freports#sso" });
  });

  it("accepts a pageUrl with an empty segment", () => {
    expect(
      decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/_serverFn/abc` },
        { pageUrl: "/reports//2024" },
      ),
    ).toEqual({ action: "redirect", to: "/login?next=%2Freports%2F%2F2024" });
  });

  it("puts the pageUrl option in next instead of the request URL", () => {
    expect(
      decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/_serverFn/abc` },
        { pageUrl: "/reports?tab=open" },
      ),
    ).toEqual({ action: "redirect", to: "/login?next=%2Freports%3Ftab%3Dopen" });
  });

  it("puts the sign-in options on the redirect, the same URL signIn() builds", () => {
    expect(
      decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/reports` },
        { accountName: "ada@example.com", flowPurpose: "register", teamId: "team-1" },
      ),
    ).toEqual({
      action: "redirect",
      to: "/login?account_name=ada%40example.com&flow_purpose=register&team_id=team-1&next=%2Freports",
    });
  });

  it("adds nothing to the redirect for an omitted sign-in option", () => {
    expect(
      decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/reports` },
        { accountName: undefined, flowPurpose: undefined, teamId: undefined },
      ),
    ).toEqual({ action: "redirect", to: "/login?next=%2Freports" });
  });

  it.each(REFUSED_OPTIONS)("refuses %s without echoing it", (_name, options) => {
    expect(() => {
      decideEnsureAuthenticated({ auth: signedOut, url: `${APP}/reports` }, options);
    }).toThrow(
      expect.objectContaining({
        code: "E_ZITADEL_NAVIGATION_REFUSED",
        message: expect.stringMatching(/^ensureAuthenticated\(\) refused to navigate: /),
      }),
    );
    expect(() => {
      decideEnsureAuthenticated({ auth: signedOut, url: `${APP}/reports` }, options);
    }).toThrow(expect.objectContaining({ message: expect.not.stringMatching(/secret-/) }));
  });

  it("opens the page for a signed-in visitor even when an option is not acceptable", () => {
    expect(
      decideEnsureAuthenticated(
        { auth: signedIn, url: `${APP}/reports` },
        {
          accountName: "ada\n",
          teamId: "t".repeat(129),
        },
      ),
    ).toEqual({ action: "open", auth: signedIn });
  });

  it("sends a signed-out visitor to a loginPath with non-Latin characters", () => {
    expect(
      decideEnsureAuthenticated({ auth: signedOut, url: `${APP}/reports` }, { loginPath: "/登录" }),
    ).toEqual({ action: "redirect", to: "/%E7%99%BB%E5%BD%95?next=%2Freports" });
  });

  it("puts a pageUrl with non-Latin characters in next", () => {
    expect(
      decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/_serverFn/abc` },
        { pageUrl: "/报告?标签=打开" },
      ),
    ).toEqual({
      action: "redirect",
      to: "/login?next=%2F%25E6%258A%25A5%25E5%2591%258A%3F%25E6%25A0%2587%25E7%25AD%25BE%3D%25E6%2589%2593%25E5%25BC%2580",
    });
  });

  it("refuses a pageUrl that is not an http or https URL", () => {
    expect(() => {
      return decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/_serverFn/abc` },
        { pageUrl: "javascript:alert(1)" },
      );
    }).toThrow("pageUrl must be");
  });

  it("uses only the path and query of the pageUrl option", () => {
    expect(
      decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/_serverFn/abc` },
        { pageUrl: "https://other.example/reports?tab=open" },
      ),
    ).toEqual({ action: "redirect", to: "/login?next=%2Freports%3Ftab%3Dopen" });
  });

  it("refuses a pageUrl option that is the login page", () => {
    expect(() => {
      return decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/_serverFn/abc` },
        { pageUrl: "/login" },
      );
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_ENSURE_LOGIN_BEHIND_GUARD" }));
  });

  it("honors a custom login path", () => {
    expect(
      decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/a` },
        { loginPath: "/app/sign-in" },
      ),
    ).toEqual({ action: "redirect", to: "/app/sign-in?next=%2Fa" });
  });

  it("does not redirect when the session could not be judged", () => {
    expect(
      decideEnsureAuthenticated({ auth: signedOut, undecided: true, url: `${APP}/reports` }),
    ).toEqual({ action: "unavailable" });
  });

  it("replaces a next the request already carries", () => {
    expect(
      decideEnsureAuthenticated({
        auth: signedOut,
        url: `${APP}/a?next=https%3A%2F%2Fevil.com&x=1`,
      }),
    ).toEqual({ action: "redirect", to: "/login?next=%2Fa%3Fx%3D1" });
  });

  it("refuses a hostile login path", () => {
    expect(() => {
      decideEnsureAuthenticated({ auth: signedOut, url: `${APP}/a` }, { loginPath: "//evil.com" });
    }).toThrow("loginPath");
  });

  it("throws when the request is for the login path", () => {
    expect(() => {
      decideEnsureAuthenticated({ auth: signedOut, url: `${APP}/login/` });
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_ENSURE_LOGIN_BEHIND_GUARD" }));
  });

  it("ignores the basePath option when it looks for the sign-in page", () => {
    expect(() => {
      decideEnsureAuthenticated({ auth: signedOut, url: `${APP}/app/login` }, { basePath: "/app" });
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_ENSURE_LOGIN_BEHIND_GUARD" }));
  });

  it.each(["//evil.example/x", "/\\evil.example/x", "/\t/evil.example/x"])(
    "refuses the pageUrl %j that a browser reads as another site",
    (pageUrl) => {
      expect(() => {
        return decideEnsureAuthenticated({ auth: signedOut, url: `${APP}/a` }, { pageUrl });
      }).toThrow("pageUrl must be a relative path");
    },
  );

  it("finds a sign-in page at the root of the basePath", () => {
    expect(() => {
      return decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/app` },
        { basePath: "/app", loginPath: "/app" },
      );
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_ENSURE_LOGIN_BEHIND_GUARD" }));
  });

  it("refuses a basePath that does not start with a slash", () => {
    expect(() => {
      return decideEnsureAuthenticated({ auth: signedOut, url: `${APP}/a` }, { basePath: "app" });
    }).toThrow("basePath must be");
  });

  it("does not take a longer path for the basePath", () => {
    expect(
      decideEnsureAuthenticated(
        { auth: signedOut, url: `${APP}/application/login` },
        { basePath: "/app" },
      ),
    ).toEqual({ action: "redirect", to: "/login?next=%2Fapplication%2Flogin" });
  });

  it("opens a signed-in visitor on the sign-in path under the basePath", () => {
    expect(
      decideEnsureAuthenticated({ auth: signedIn, url: `${APP}/app/login` }, { basePath: "/app" }),
    ).toEqual({ action: "open", auth: signedIn });
  });
});

describe("decideEnsureUnauthenticated", () => {
  const signedIn = {
    isAuthenticated: true,
    session: {
      userId: "u1",
      identifier: null,
      identifierProperty: null,
      display: null,
      token: "t",
    },
  } as const;
  const signedOut = { isAuthenticated: false, session: null } as const;

  it("accepts a pageUrl with an empty segment", () => {
    expect(
      decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/_serverFn/abc` },
        { pageUrl: "/reports//2024" },
      ),
    ).toEqual({ action: "redirect", to: "/" });
  });

  it("stays on a request path that starts with two slashes and carries a pending sign-in", () => {
    expect(decideEnsureUnauthenticated({ auth: signedIn, url: `${APP}//login?flow=abc` })).toEqual({
      action: "open",
      auth: signedIn,
    });
  });

  it("keeps the fragment of the redirectTo path", () => {
    expect(
      decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/login` },
        { redirectTo: "/home#top" },
      ),
    ).toEqual({ action: "redirect", to: "/home#top" });
  });

  it("stays when the pageUrl option carries a pending sign-in", () => {
    expect(
      decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/_serverFn/abc` },
        { pageUrl: "/login?flow=abc" },
      ),
    ).toEqual({ action: "open", auth: signedIn });
  });

  it.each(["flow_purpose=foo", "flow_purpose=login", "flow_purpose=register"])(
    "redirects a signed-in visitor when the purpose needs no signed-in visitor: %s",
    (query) => {
      expect(
        decideEnsureUnauthenticated({ auth: signedIn, url: `${APP}/login?${query}` }).action,
      ).toBe("redirect");
    },
  );

  it("redirects a signed-in visitor to the default page", () => {
    expect(decideEnsureUnauthenticated({ auth: signedIn, url: `${APP}/login` })).toEqual({
      action: "redirect",
      to: "/",
    });
  });

  it("redirects a signed-in visitor to redirectTo", () => {
    expect(
      decideEnsureUnauthenticated({ auth: signedIn, url: `${APP}/login` }, { redirectTo: "/home" }),
    ).toEqual({ action: "redirect", to: "/home" });
  });

  it("leaves a signed-out visitor on the page", () => {
    expect(decideEnsureUnauthenticated({ auth: signedOut, url: `${APP}/login` })).toEqual({
      action: "open",
      auth: signedOut,
    });
  });

  it.each([
    "auth_request=abc",
    "flow=abc",
    "flow_purpose=reauth",
    "flow_purpose=link_account",
    "flow_purpose=profiling",
  ])("keeps a pending sign-in open: %s", (query) => {
    expect(
      decideEnsureUnauthenticated({ auth: signedIn, url: `${APP}/login?${query}` }).action,
    ).toBe("open");
  });

  it.each(HOSTILE_PATHS)("refuses the shared hostile redirectTo for %s", (_name, redirectTo) => {
    expect(() => {
      decideEnsureUnauthenticated({ auth: signedIn, url: `${APP}/login` }, { redirectTo });
    }).toThrow("redirectTo must be a relative path");
  });

  it("refuses a hostile redirectTo", () => {
    expect(() => {
      decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/login` },
        { redirectTo: "https://evil.com" },
      );
    }).toThrow("redirectTo");
  });

  it("refuses a redirectTo that the browser reads as another site", () => {
    expect(() => {
      return decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/login` },
        { redirectTo: "/\t/evil.example" },
      );
    }).toThrow("redirectTo must be a relative path");
  });

  it("ignores the basePath option when it looks for a page that is its own redirectTo", () => {
    expect(() => {
      return decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/app` },
        { basePath: "/app" },
      );
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_ENSURE_REDIRECT_LOOP" }));
  });

  it("refuses a basePath that ends with a slash", () => {
    expect(() => {
      return decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/login` },
        { basePath: "/app/" },
      );
    }).toThrow("basePath must not end");
  });

  it("keeps a redirectTo on the request when the pageUrl is on another host", () => {
    expect(
      decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/login` },
        { pageUrl: "https://other.example/login" },
      ),
    ).toEqual({ action: "redirect", to: "/" });
  });

  it("compares a redirectTo with the origin of the request, not of the pageUrl", () => {
    expect(() => {
      return decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/login` },
        { pageUrl: "https://other.example/p", redirectTo: "/\t/other.example/x" },
      );
    }).toThrow("redirectTo must be a relative path");
  });

  it.each(["//evil.example/x", "/\\evil.example/x", "/\t/evil.example/x"])(
    "refuses the pageUrl %j that a browser reads as another site",
    (pageUrl) => {
      expect(() => {
        return decideEnsureUnauthenticated({ auth: signedIn, url: `${APP}/login` }, { pageUrl });
      }).toThrow("pageUrl must be a relative path");
    },
  );

  it("refuses a redirectTo that is the requested page", () => {
    expect(() => {
      return decideEnsureUnauthenticated({ auth: signedIn, url: `${APP}/` });
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_ENSURE_REDIRECT_LOOP" }));
  });

  it("keeps the query of a redirectTo", () => {
    expect(
      decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/login` },
        { redirectTo: "/home?tab=open" },
      ),
    ).toEqual({ action: "redirect", to: "/home?tab=open" });
  });

  it("names redirectTo when it is not a relative path", () => {
    expect(() => {
      decideEnsureUnauthenticated(
        { auth: signedIn, url: `${APP}/login` },
        { redirectTo: "https://evil.example" },
      );
    }).toThrow("redirectTo must be");
  });
});
