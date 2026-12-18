/**
 * The server middleware contract (`@zitadel/server-sdk-contract/middleware`)
 * for SvelteKit: this file is the glue between its cases and this SDK's handler.
 */

import type { RequestEvent } from "@sveltejs/kit";
import type { Handle } from "@sveltejs/kit/hooks";

import { afterEach, describe, expect, expectTypeOf, vi } from "vitest";
import { HttpResponse, http } from "msw";

import type { ZitadelAuthResult } from "@zitadel/sdk-core/middleware";
import type { Served, ServeInit, ServeOptions } from "@zitadel/server-sdk-contract/middleware";

import { it } from "@zitadel/api-mock/vitest";
import { describeServerMiddleware } from "@zitadel/server-sdk-contract/middleware";

import { createZitadelHandle, getAuth } from "../handle";

/**
 * The Zitadel backend every proxied request is forwarded to. The mock answers any request to it.
 */
const UPSTREAM = "http://zitadel.test";

async function serve(
  url: string,
  init: ServeInit = {},
  options: ServeOptions = {},
): Promise<Served> {
  const jar = new Map<string, string>();
  for (const part of (init.headers?.cookie ?? "").split(";")) {
    const idx = part.indexOf("=");
    if (idx !== -1) {
      jar.set(part.slice(0, idx).trim(), part.slice(idx + 1).trim());
    }
  }
  // The `Set-Cookie` values SvelteKit adds to the response `resolve` produces.
  const written: string[] = [];
  const requestUrl = new URL(url);
  // What SvelteKit gives an attribute a call leaves out: Secure everywhere but
  // http://localhost.
  const withDefaults = (opts: CookieOptions): CookieOptions => ({
    httpOnly: true,
    sameSite: "lax",
    secure: !(requestUrl.hostname === "localhost" && requestUrl.protocol === "http:"),
    ...opts,
  });
  const event = {
    url: new URL(url),
    request: new Request(url, { method: init.method ?? "GET", headers: init.headers }),
    cookies: {
      get: (name: string) => jar.get(name),
      getAll: () => [...jar.entries()].map(([name, value]) => ({ name, value })),
      set: (name: string, value: string, opts: CookieOptions) => {
        jar.set(name, value);
        written.push(serializeCookie(name, value, withDefaults(opts)));
      },
      delete: (name: string, opts: CookieOptions) => {
        jar.delete(name);
        written.push(serializeCookie(name, "", { ...withDefaults(opts), maxAge: 0 }));
      },
    },
    locals: {} as Record<string, unknown>,
    getClientAddress: () => {
      if (!init.clientIp) {
        throw new Error("Could not determine clientAddress");
      }
      return init.clientIp;
    },
  } as unknown as RequestEvent;
  const resolve = vi.fn().mockResolvedValue(new Response("ok", { status: 200 }));
  const response = (await createZitadelHandle(options)({
    event,
    resolve,
  } as unknown as Parameters<Handle>[0])) as Response;
  const headers = new Headers(response.headers);
  for (const cookie of written) {
    headers.append("set-cookie", cookie);
  }
  return {
    answered: resolve.mock.calls.length === 0,
    status: response.status,
    headers,
    auth: event.locals.zitadelAuth as ZitadelAuthResult | undefined,
    body: await response.text(),
  };
}

/** The options `event.cookies.set` and `delete` take. */
interface CookieOptions {
  readonly path: string;
  readonly httpOnly?: boolean;
  readonly sameSite?: string;
  readonly secure?: boolean;
  readonly maxAge?: number;
  readonly encode?: (value: string) => string;
}

/** The `Set-Cookie` value SvelteKit writes for `event.cookies.set(name, value, opts)`. */
function serializeCookie(name: string, value: string, opts: CookieOptions): string {
  const attributes = [`${name}=${(opts.encode ?? encodeURIComponent)(value)}`, `Path=${opts.path}`];
  if (opts.maxAge !== undefined) {
    attributes.push(`Max-Age=${opts.maxAge}`);
  }
  if (opts.httpOnly) {
    attributes.push("HttpOnly");
  }
  if (opts.sameSite) {
    attributes.push(`SameSite=${opts.sameSite}`);
  }
  if (opts.secure) {
    attributes.push("Secure");
  }
  return attributes.join("; ");
}

function configureSecret(configured?: string, environment?: string): ServeOptions {
  vi.stubEnv("ZITADEL_PROJECT_SECRET", environment);
  return { projectSecret: configured };
}

function configureProject(configured?: string, environment?: string): ServeOptions {
  vi.stubEnv("ZITADEL_PROJECT_ID", environment);
  vi.stubEnv("VITE_ZITADEL_PROJECT_ID", undefined);
  return { projectId: configured };
}

async function readAuth(context: unknown): Promise<ZitadelAuthResult> {
  return getAuth({ locals: context ?? {} } as unknown as RequestEvent);
}

function expectHandlerType(): void {
  expectTypeOf(createZitadelHandle({ url: "http://localhost:4000" })).toExtend<Handle>();
}

describeServerMiddleware({
  serve,
  configureSecret,
  configureProject,
  readAuth,
  expectHandlerType,
  checksSessionsOnPublicRoutes: true,
});

describe("protected routes and encoded paths", () => {
  const options = {
    url: "http://localhost:4000",
    projectId: "project",
    protectedRoutes: ["/admin*"],
    loginPath: "/login",
  };

  it.each(["/admin", "/%61dmin", "/ad%6Din/x"])(
    "sends a signed-out visitor of %s to the login page",
    async (path) => {
      const served = await serve(`http://localhost:3000${path}`, {}, options);

      expect(served.status).toBe(302);
      expect(served.headers.get("location")).toContain("/login");
    },
  );
});

describe("an empty backend URL", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("counts as unset, so the proxy uses the next source", async ({ server, requests }) => {
    server.use(http.get(`${UPSTREAM}/*`, () => new HttpResponse("{}")));
    vi.stubEnv("ZITADEL_URL", UPSTREAM);

    await serve("http://localhost:3000/__nextgen/ping", {}, { url: "" });

    expect(requests.map((request) => new URL(request.url).pathname)).toEqual(["/ping"]);
  });
});

describe("an empty project secret", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it.for([
    ["", "", null],
    ["", "from-env", "Bearer from-env"],
    ["from-option", "from-env", "Bearer from-option"],
  ] as const)(
    "with option %j and environment %j sends %s",
    async ([option, environment, expected], { server, requests }) => {
      server.use(http.post(`${UPSTREAM}/*`, () => HttpResponse.json({})));
      vi.stubEnv("ZITADEL_PROJECT_SECRET", environment);

      await serve(
        "http://localhost:3000/__nextgen/api/v1/projects/proj_test/sessions/exchange",
        { method: "POST" },
        { url: UPSTREAM, projectSecret: option },
      );

      expect(requests).toHaveLength(1);
      expect(requests[0]?.headers.get("authorization") ?? null).toBe(expected);
    },
  );
});

describe("proxied OAuth paths of another project", () => {
  it.each([
    "/__nextgen/.well-known/oauth-authorization-server/oauth/other",
    "/__nextgen/.well-known/openid-configuration/oauth/other",
    "/__nextgen/%6Fauth/other/authorize",
    "/__nextgen/oauth%2Fother",
  ])("answers 404 for %s", async (path) => {
    const served = await serve(
      `http://localhost:3000${path}`,
      {},
      { url: "http://localhost:4000", projectId: "project" },
    );

    expect(served.status).toBe(404);
  });

  it("forwards the issuer of its own project to the backend", async ({ server, requests }) => {
    server.use(http.get(`${UPSTREAM}/*`, () => new HttpResponse("{}")));

    await serve(
      "http://localhost:3000/__nextgen/oauth/project/x",
      {},
      { url: UPSTREAM, projectId: "project" },
    );

    expect(requests.map((request) => new URL(request.url).pathname)).toEqual(["/oauth/project/x"]);
  });
});

describe("an unsafe login path", () => {
  it.each(["//evil.com", "https://evil.com", "/\\evil.com"])("throws for %s", async (loginPath) => {
    await expect(
      serve("http://localhost:3000/admin", {}, { projectId: "project", loginPath }),
    ).rejects.toThrow(/loginPath must be a relative path/);
  });

  it("accepts /login", async () => {
    const served = await serve(
      "http://localhost:3000/admin",
      {},
      { projectId: "project", protectedRoutes: ["/admin"], loginPath: "/login" },
    );

    expect(served.status).toBe(302);
  });
});

describe("a cleared session cookie", () => {
  it("carries Max-Age=0 and Secure over https", async () => {
    const served = await serve(
      "https://localhost:3000/admin",
      {
        headers: {
          cookie: "__Host-zitadel_session_project=dead",
          "x-forwarded-proto": "https",
        },
      },
      { url: UPSTREAM, projectId: "project", protectedRoutes: ["/admin"] },
    );
    const cleared = served.headers.getSetCookie()[0];

    expect(cleared).toMatch(/^__Host-zitadel_session_project=;/);
    expect(cleared).toMatch(/; Max-Age=0(;|$)/i);
    expect(cleared).toMatch(/; Secure(;|$)/i);
  });
});

describe("a request with the internal auth header", () => {
  it("is refused with a plain text 400", async () => {
    const served = await serve("http://localhost:3000/", {
      headers: { "x-zitadel-auth-token": "forged" },
    });

    expect(served.status).toBe(400);
    expect(served.headers.get("content-type")).toMatch(/^text\/plain/);
    expect(served.body).toBe("Bad Request");
  });
});

describe("proxied request headers", () => {
  it("reach the backend with the empty ones, without the hop-by-hop ones", async ({
    server,
    requests,
  }) => {
    server.use(http.get(`${UPSTREAM}/*`, () => new HttpResponse("{}")));

    await serve(
      "http://localhost:3000/__nextgen/ping",
      { headers: { "x-custom": "kept", "x-empty": "", "keep-alive": "timeout=5" } },
      { url: UPSTREAM },
    );

    expect(requests[0]?.headers.get("x-custom")).toBe("kept");
    expect(requests[0]?.headers.get("x-empty")).toBe("");
    expect(requests[0]?.headers.get("keep-alive")).toBeNull();
  });
});

describe("proxied requests without a body", () => {
  it("reach the backend as a POST with no body", async ({ server, requests }) => {
    server.use(http.post(`${UPSTREAM}/*`, () => new HttpResponse("{}")));

    const served = await serve(
      "http://localhost:3000/__nextgen/ping",
      { method: "POST" },
      { url: UPSTREAM },
    );

    expect(served.status).toBe(200);
    expect(
      await Promise.all(
        requests.map(async (request) => ({ method: request.method, body: await request.text() })),
      ),
    ).toEqual([{ method: "POST", body: "" }]);
  });
});

describe("a proxied redirect", () => {
  it("keeps a path that starts with two slashes on the origin of the request", async ({
    server,
  }) => {
    server.use(
      http.get(
        `${UPSTREAM}/*`,
        () =>
          new HttpResponse(null, {
            status: 302,
            headers: { location: `${UPSTREAM}//evil.example/x?a=1` },
          }),
      ),
    );

    const served = await serve("http://localhost:3000/__nextgen/ping", {}, { url: UPSTREAM });

    expect(served.status).toBe(302);
    expect(served.headers.get("location")).toBe("http://localhost:3000/evil.example/x?a=1");
  });
});

describe("a handoff exchange", () => {
  it.for([
    [{ "sec-fetch-site": "same-origin" }, "Bearer secret"],
    [{ "sec-fetch-site": "cross-site" }, null],
    [{ origin: "http://localhost:3000" }, "Bearer secret"],
    [{ origin: "http://evil.example" }, null],
  ] as const)(
    "sent with %j reaches the server with the authorization %s",
    async ([headers, expected], { server, requests }) => {
      server.use(http.post(`${UPSTREAM}/*`, () => HttpResponse.json({})));

      await serve(
        "http://localhost:3000/__nextgen/projects/proj_test/sessions/exchange",
        { method: "POST", headers },
        { url: UPSTREAM, projectId: "project", projectSecret: "secret" },
      );

      expect(requests[0]?.headers.get("authorization") ?? null).toBe(expected);
    },
  );
});

describe("a login redirect", () => {
  it("is an absolute URL on the origin of the request and carries the requested path", async () => {
    const served = await serve(
      "http://localhost:3000/admin/users?tab=open",
      {},
      {
        url: "http://localhost:4000",
        projectId: "project",
        protectedRoutes: ["/admin*"],
        loginPath: "/login",
      },
    );

    expect(served.status).toBe(302);
    expect(served.headers.get("location")).toBe(
      "http://localhost:3000/login?next=%2Fadmin%2Fusers%3Ftab%3Dopen",
    );
  });
});
