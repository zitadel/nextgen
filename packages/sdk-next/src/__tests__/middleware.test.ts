/**
 * The server middleware contract (`@zitadel/server-sdk-contract/middleware`)
 * for Next.js: this file is the glue between its cases and this SDK's handler.
 */

import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { NextRequest } from "next/server";

import { afterEach, beforeAll, describe, expect, expectTypeOf, it, vi } from "vitest";

import type { ZitadelAuthResult } from "@zitadel/sdk-core/middleware";
import type { Served, ServeInit, ServeOptions } from "@zitadel/server-sdk-contract/middleware";

import { describeServerMiddleware } from "@zitadel/server-sdk-contract/middleware";

import { getAuth } from "../auth.js";
import { zitadelMiddleware } from "../middleware";

/** The backend the proxied requests of this file go to. */
const BACKEND = "http://zitadel.test";

/**
 * `it` with the backend at {@link BACKEND}, which answers every request with an empty JSON object,
 * and `requests`: every request the backend received, in the order it arrived.
 */
const withBackend = mockIt.extend<{ requests: Request[] }>({
  requests: [
    async ({ server }, use) => {
      const requests: Request[] = [];
      server.use(
        http.all(`${BACKEND}/*`, ({ request }) => {
          requests.push(request);
          return HttpResponse.json({});
        }),
      );
      await use(requests);
    },
    { auto: true },
  ],
});

const mockHeaders = vi.hoisted(() => new Map<string, string>());

vi.mock("next/headers", () => ({
  headers: vi.fn(() => Promise.resolve({ get: (name: string) => mockHeaders.get(name) ?? null })),
}));

// A cold import of auth.ts inside readAuth can consume the first test's entire timeout.
const loadAuth = vi.hoisted(() => vi.fn());
vi.mock("../auth.js", async (importOriginal) => {
  loadAuth();
  return importOriginal();
});

beforeAll(() => {
  expect(
    loadAuth,
    "Import getAuth at module scope before the middleware tests run",
  ).toHaveBeenCalled();
});

async function serve(
  url: string,
  init: ServeInit = {},
  options: ServeOptions = {},
): Promise<Served> {
  const request = new NextRequest(url, {
    method: init.method ?? "GET",
    headers: init.headers,
  });
  // Next 15 exposes the runtime-provided address as `request.ip`; a header never stands in for it.
  Object.defineProperty(request, "ip", { value: init.clientIp });
  const response = await zitadelMiddleware(request, options);
  const continued = response.headers.has("x-middleware-next");
  // Next.js hands server components the request headers with the middleware's overrides applied.
  const inbound = new Headers(request.headers);
  for (const [name, value] of response.headers) {
    if (name.startsWith("x-middleware-request-")) {
      inbound.set(name.slice("x-middleware-request-".length), value);
    }
  }
  const auth = continued
    ? await readAuth({ "x-zitadel-auth-token": inbound.get("x-zitadel-auth-token") ?? "" }, options)
    : undefined;
  return {
    answered: !continued,
    status: response.status,
    headers: response.headers,
    auth,
    body: await response.text(),
  };
}

function configureSecret(configured?: string, environment?: string): ServeOptions {
  vi.stubEnv("ZITADEL_PROJECT_SECRET", environment);
  return { projectSecret: configured };
}

function configureProject(configured?: string, environment?: string): ServeOptions {
  vi.stubEnv("ZITADEL_PROJECT_ID", environment);
  vi.stubEnv("NEXT_PUBLIC_ZITADEL_PROJECT_ID", undefined);
  return { projectId: configured };
}

async function readAuth(context: unknown, options: ServeOptions = {}): Promise<ZitadelAuthResult> {
  mockHeaders.clear();
  for (const [name, value] of Object.entries((context ?? {}) as Record<string, string>)) {
    mockHeaders.set(name, value);
  }
  return getAuth(options);
}

function expectHandlerType(): void {
  expectTypeOf(zitadelMiddleware).toExtend<(request: NextRequest) => Promise<Response>>();
}

describeServerMiddleware({
  serve,
  configureSecret,
  configureProject,
  readAuth,
  expectHandlerType,
  checksSessionsOnPublicRoutes: false,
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

  withBackend("counts as unset, so the proxy uses the next source", async ({ requests }) => {
    vi.stubEnv("ZITADEL_URL", BACKEND);

    await serve("http://localhost:3000/__nextgen/ping", {}, { url: "" });

    expect(requests.map((request) => new URL(request.url).pathname)).toEqual(["/ping"]);
  });
});

describe("an empty project secret", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  withBackend.for([
    ["", "", null],
    ["", "from-env", "Bearer from-env"],
    ["from-option", "from-env", "Bearer from-option"],
  ])(
    "with option %j and environment %j sends %s",
    async ([option, environment, expected], { requests }) => {
      vi.stubEnv("ZITADEL_PROJECT_SECRET", environment);

      await serve(
        "http://localhost:3000/__nextgen/api/v1/projects/proj_test/sessions/exchange",
        { method: "POST" },
        { url: BACKEND, projectSecret: option },
      );

      expect(requests).toHaveLength(1);
      expect(requests[0]?.headers.get("authorization")).toBe(expected);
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

  withBackend("forwards the issuer of its own project to the backend", async ({ requests }) => {
    await serve(
      "http://localhost:3000/__nextgen/oauth/project/x",
      {},
      { url: BACKEND, projectId: "project" },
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
  withBackend("carries Max-Age=0 and Secure over https", async ({ server }) => {
    server.use(http.all(`${BACKEND}/*`, () => new HttpResponse(null, { status: 401 })));

    const served = await serve(
      "https://localhost:3000/admin",
      {
        headers: {
          cookie: "__Host-zitadel_session_project=dead",
          "x-forwarded-proto": "https",
        },
      },
      { url: BACKEND, projectId: "project", protectedRoutes: ["/admin"] },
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
  withBackend(
    "reach the backend with the empty ones, without the hop-by-hop ones",
    async ({ requests }) => {
      await serve(
        "http://localhost:3000/__nextgen/ping",
        { headers: { "x-custom": "kept", "x-empty": "", "keep-alive": "timeout=5" } },
        { url: BACKEND },
      );

      const [received] = requests;
      expect(received?.headers.get("x-custom")).toBe("kept");
      expect(received?.headers.get("x-empty")).toBe("");
      expect(received?.headers.get("keep-alive")).toBeNull();
    },
  );
});

describe("proxied requests without a body", () => {
  withBackend("reach the backend as a POST with no body", async ({ requests }) => {
    const served = await serve(
      "http://localhost:3000/__nextgen/ping",
      { method: "POST" },
      { url: BACKEND },
    );

    expect(served.status).toBe(200);
    expect(requests.map((request) => request.method)).toEqual(["POST"]);
    expect(await requests[0]?.text()).toBe("");
  });
});

describe("a proxied redirect", () => {
  withBackend(
    "keeps a path that starts with two slashes on the origin of the request",
    async ({ server }) => {
      server.use(
        http.all(
          `${BACKEND}/*`,
          () =>
            new HttpResponse(null, {
              status: 302,
              headers: { location: `${BACKEND}//evil.example/x?a=1` },
            }),
        ),
      );

      const served = await serve("http://localhost:3000/__nextgen/ping", {}, { url: BACKEND });

      expect(served.status).toBe(302);
      expect(served.headers.get("location")).toBe("http://localhost:3000/evil.example/x?a=1");
    },
  );
});

describe("a handoff exchange", () => {
  withBackend.for([
    [{ "sec-fetch-site": "same-origin" }, "Bearer secret"],
    [{ "sec-fetch-site": "cross-site" }, null],
    [{ origin: "http://localhost:3000" }, "Bearer secret"],
    [{ origin: "http://evil.example" }, null],
  ])(
    "sent with %j reaches the server with the authorization %s",
    async ([headers, expected], { requests }) => {
      await serve(
        "http://localhost:3000/__nextgen/projects/proj_test/sessions/exchange",
        { method: "POST", headers },
        { url: BACKEND, projectId: "project", projectSecret: "secret" },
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
