/**
 * The server middleware contract (`@zitadel/server-sdk-contract/middleware`)
 * for Astro: this file is the glue between its cases and this SDK's middleware.
 */

import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import type { APIContext, MiddlewareHandler } from "astro";

import { afterEach, describe, expect, expectTypeOf, it, vi } from "vitest";

import type { ZitadelAuthResult } from "@zitadel/sdk-core/middleware";
import type { Served, ServeInit, ServeOptions } from "@zitadel/server-sdk-contract/middleware";

import { describeServerMiddleware } from "@zitadel/server-sdk-contract/middleware";

import {
  createZitadelMiddleware,
  ensureAuthenticated,
  ensureUnauthenticated,
  getAuth,
} from "../middleware";

/**
 * Builds the request event Astro hands to a middleware.
 *
 * @param url - The request URL.
 * @param init - The method, headers and client address of the request.
 * @param prerendered - Whether the page is rendered at build.
 * @returns The event, with the locals it will be written to.
 */
function contextFor(url: string, init: ServeInit = {}, prerendered = false): APIContext {
  const jar = new Map<string, string>();
  for (const part of (init.headers?.cookie ?? "").split(";")) {
    const idx = part.indexOf("=");
    if (idx !== -1) {
      jar.set(part.slice(0, idx).trim(), part.slice(idx + 1).trim());
    }
  }
  return {
    url: new URL(url),
    request: new Request(url, {
      method: init.method ?? "GET",
      headers: init.headers,
    }),
    cookies: {
      get: (name: string) => {
        const value = jar.get(name);
        return value === undefined ? undefined : { value };
      },
    },
    locals: {} as Record<string, unknown>,
    isPrerendered: prerendered,
    get clientAddress() {
      if (!init.clientIp) {
        throw new Error("Could not determine clientAddress");
      }
      return init.clientIp;
    },
  } as unknown as APIContext;
}

async function serve(
  url: string,
  init: ServeInit = {},
  options: ServeOptions = {},
): Promise<Served> {
  const event = contextFor(url, init);
  let continued = 0;
  const response = await createZitadelMiddleware(options)(event, async () => {
    continued += 1;
    return new Response("ok", { status: 200 });
  });
  return {
    answered: continued === 0,
    status: response.status,
    headers: new Headers(response.headers),
    auth: event.locals.zitadelAuth as ZitadelAuthResult | undefined,
    body: await response.text(),
  };
}

function configureSecret(configured?: string, environment?: string): ServeOptions {
  vi.stubEnv("ZITADEL_PROJECT_SECRET", environment);
  return { projectSecret: configured };
}

function configureProject(configured?: string, environment?: string): ServeOptions {
  vi.stubEnv("ZITADEL_PROJECT_ID", environment);
  vi.stubEnv("PUBLIC_ZITADEL_PROJECT_ID", undefined);
  return { projectId: configured };
}

async function readAuth(event: unknown): Promise<ZitadelAuthResult> {
  return getAuth({ locals: event ?? {} } as unknown as APIContext);
}

function expectHandlerType(): void {
  expectTypeOf(
    createZitadelMiddleware({ url: "http://localhost:4000" }),
  ).toExtend<MiddlewareHandler>();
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

  it("counts as unset, so the proxy uses the next source", async () => {
    const requested: string[] = [];
    const backend = createServer((request, response) => {
      requested.push(request.url ?? "");
      response.end("{}");
    });
    await new Promise<void>((resolve) => backend.listen(0, "127.0.0.1", resolve));
    const { port } = backend.address() as AddressInfo;
    vi.stubEnv("ZITADEL_URL", `http://127.0.0.1:${port}`);

    try {
      await serve("http://localhost:3000/__nextgen/ping", {}, { url: "" });
    } finally {
      await new Promise((resolve) => backend.close(resolve));
    }

    expect(requested).toEqual(["/ping"]);
  });
});

describe("an empty project secret", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it.each([
    ["", "", undefined],
    ["", "from-env", "Bearer from-env"],
    ["from-option", "from-env", "Bearer from-option"],
  ])("with option %j and environment %j sends %s", async (option, environment, expected) => {
    let authorization: string | undefined;
    let requested = false;
    const backend = createServer((request, response) => {
      requested = true;
      authorization = request.headers.authorization;
      response.end("{}");
    });
    await new Promise<void>((resolve) => backend.listen(0, "127.0.0.1", resolve));
    const { port } = backend.address() as AddressInfo;
    vi.stubEnv("ZITADEL_PROJECT_SECRET", environment);

    try {
      await serve(
        "http://localhost:3000/__nextgen/api/v1/projects/proj_test/sessions/exchange",
        { method: "POST" },
        { url: `http://127.0.0.1:${port}`, projectSecret: option },
      );
    } finally {
      await new Promise((resolve) => backend.close(resolve));
    }

    expect(requested).toBe(true);
    expect(authorization).toBe(expected);
  });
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

  it("forwards the issuer of its own project to the backend", async () => {
    const requested: string[] = [];
    const backend = createServer((request, response) => {
      requested.push(request.url ?? "");
      response.end("{}");
    });
    await new Promise<void>((resolve) => backend.listen(0, "127.0.0.1", resolve));
    const { port } = backend.address() as AddressInfo;

    try {
      await serve(
        "http://localhost:3000/__nextgen/oauth/project/x",
        {},
        { url: `http://127.0.0.1:${port}`, projectId: "project" },
      );
    } finally {
      await new Promise((resolve) => backend.close(resolve));
    }

    expect(requested).toEqual(["/oauth/project/x"]);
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
    const backend = createServer((_request, response) => {
      response.statusCode = 401;
      response.end();
    });
    await new Promise<void>((resolve) => backend.listen(0, "127.0.0.1", resolve));
    const { port } = backend.address() as AddressInfo;
    let cleared: string | undefined;

    try {
      const served = await serve(
        "https://localhost:3000/admin",
        {
          headers: {
            cookie: "__Host-zitadel_session_project=dead",
            "x-forwarded-proto": "https",
          },
        },
        { url: `http://127.0.0.1:${port}`, projectId: "project", protectedRoutes: ["/admin"] },
      );
      cleared = served.headers.getSetCookie()[0];
    } finally {
      await new Promise((resolve) => backend.close(resolve));
    }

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
  it("reach the backend with the empty ones, without the hop-by-hop ones", async () => {
    let received: Record<string, string | string[] | undefined> = {};
    const backend = createServer((request, response) => {
      received = request.headers;
      response.end("{}");
    });
    await new Promise<void>((resolve) => backend.listen(0, "127.0.0.1", resolve));
    const { port } = backend.address() as AddressInfo;

    try {
      await serve(
        "http://localhost:3000/__nextgen/ping",
        { headers: { "x-custom": "kept", "x-empty": "", "keep-alive": "timeout=5" } },
        { url: `http://127.0.0.1:${port}` },
      );
    } finally {
      await new Promise((resolve) => backend.close(resolve));
    }

    expect(received["x-custom"]).toBe("kept");
    expect(received["x-empty"]).toBe("");
    expect(received["keep-alive"]).toBeUndefined();
  });
});

describe("proxied requests without a body", () => {
  it("reach the backend as a POST with no body", async () => {
    const received: { method?: string; body: string }[] = [];
    const backend = createServer((request, response) => {
      const chunks: Buffer[] = [];
      request.on("data", (chunk: Buffer) => chunks.push(chunk));
      request.on("end", () => {
        received.push({ method: request.method, body: Buffer.concat(chunks).toString() });
        response.end("{}");
      });
    });
    await new Promise<void>((resolve) => backend.listen(0, "127.0.0.1", resolve));
    const { port } = backend.address() as AddressInfo;
    let status = 0;

    try {
      const served = await serve(
        "http://localhost:3000/__nextgen/ping",
        { method: "POST" },
        { url: `http://127.0.0.1:${port}` },
      );
      status = served.status;
    } finally {
      await new Promise((resolve) => backend.close(resolve));
    }

    expect(status).toBe(200);
    expect(received).toEqual([{ method: "POST", body: "" }]);
  });
});

describe("a proxied redirect", () => {
  it("keeps a path that starts with two slashes on the origin of the request", async () => {
    const backend = createServer((_request, response) => {
      const { port } = backend.address() as AddressInfo;
      response.writeHead(302, { location: `http://127.0.0.1:${port}//evil.example/x?a=1` });
      response.end();
    });
    await new Promise<void>((resolve) => backend.listen(0, "127.0.0.1", resolve));
    const { port } = backend.address() as AddressInfo;
    let status = 0;
    let location: string | null = null;

    try {
      const served = await serve(
        "http://localhost:3000/__nextgen/ping",
        {},
        { url: `http://127.0.0.1:${port}` },
      );
      status = served.status;
      location = served.headers.get("location");
    } finally {
      await new Promise((resolve) => backend.close(resolve));
    }

    expect(status).toBe(302);
    expect(location).toBe("http://localhost:3000/evil.example/x?a=1");
  });
});

describe("a handoff exchange", () => {
  it.each([
    [{ "sec-fetch-site": "same-origin" }, "Bearer secret"],
    [{ "sec-fetch-site": "cross-site" }, null],
    [{ origin: "http://localhost:3000" }, "Bearer secret"],
    [{ origin: "http://evil.example" }, null],
  ])("sent with %j reaches the server with the authorization %s", async (headers, expected) => {
    let authorization: string | null = null;
    const backend = createServer((request, response) => {
      authorization = request.headers.authorization ?? null;
      response.end();
    });
    await new Promise<void>((resolve) => backend.listen(0, "127.0.0.1", resolve));
    const { port } = backend.address() as AddressInfo;

    try {
      await serve(
        "http://localhost:3000/__nextgen/projects/proj_test/sessions/exchange",
        { method: "POST", headers },
        { url: `http://127.0.0.1:${port}`, projectId: "project", projectSecret: "secret" },
      );
    } finally {
      await new Promise((resolve) => backend.close(resolve));
    }

    expect(authorization).toBe(expected);
  });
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

  it("carries the sign-in options of the configuration, the same URL ensureAuthenticated() builds", async () => {
    const served = await serve(
      "http://localhost:3000/admin/users?tab=open",
      {},
      {
        url: "http://localhost:4000",
        projectId: "project",
        protectedRoutes: ["/admin*"],
        loginPath: "/login",
        signInOptions: {
          accountName: "ada@example.com",
          flowPurpose: "register",
          teamId: "team-1",
        },
      },
    );

    const location = new URL(served.headers.get("location") ?? "");
    expect(served.status).toBe(302);
    expect(location.pathname).toBe("/login");
    expect(Object.fromEntries(location.searchParams)).toEqual({
      account_name: "ada@example.com",
      flow_purpose: "register",
      team_id: "team-1",
      next: "/admin/users?tab=open",
    });
  });
});

describe("a prerendered page", () => {
  it("passes to the next step without reading the request or writing the locals", async () => {
    const event = contextFor("http://localhost:3000/about", {}, true);
    let continued = 0;

    const response = await createZitadelMiddleware({
      url: "http://localhost:4000",
      projectId: "project",
      protectedRoutes: ["/admin*"],
    })(event, async () => {
      continued += 1;
      return new Response("built");
    });

    expect(continued).toBe(1);
    expect(await response.text()).toBe("built");
    expect(event.locals.zitadelAuth).toBeUndefined();
  });

  it("throws when the page is protected, so a build cannot publish it", async () => {
    const event = contextFor("http://localhost:3000/admin", {}, true);

    await expect(
      createZitadelMiddleware({ protectedRoutes: ["/admin*"] })(event, async () => {
        return new Response("built");
      }),
    ).rejects.toThrow("/admin is in protectedRoutes but is prerendered");
  });

  it("passes an ignored page that is also protected, as at runtime", async () => {
    const event = contextFor("http://localhost:3000/admin/help", {}, true);

    const response = await createZitadelMiddleware({
      protectedRoutes: ["/admin*"],
      ignoredRoutes: ["/admin/help"],
    })(event, async () => {
      return new Response("built");
    });

    expect(await response.text()).toBe("built");
  });
});

const SIGNED_IN: ZitadelAuthResult = {
  isAuthenticated: true,
  session: {
    userId: "user-1",
    identifier: "ada@example.com",
    identifierProperty: "email",
    display: "Ada",
    token: "token",
  },
};
const SIGNED_OUT: ZitadelAuthResult = { isAuthenticated: false, session: null };

function requestEvent(
  path: string,
  auth: ZitadelAuthResult,
  undecided = false,
  isPrerendered = false,
  zitadelLoginPath?: string,
): Pick<APIContext, "locals" | "url" | "isPrerendered"> {
  return {
    url: new URL(`https://app.example.com${path}`),
    isPrerendered,
    locals: { zitadelAuth: auth, zitadelUndecided: undecided, zitadelLoginPath },
  } as unknown as Pick<APIContext, "locals" | "url" | "isPrerendered">;
}

function redirectOf(result: unknown): Response {
  return (result as { redirect: Response }).redirect;
}

describe("ensureAuthenticated", () => {
  it("returns the state of a signed-in visitor", () => {
    expect(ensureAuthenticated(requestEvent("/reports", SIGNED_IN))).toEqual(SIGNED_IN);
  });

  it("redirects a signed-out visitor to the login page with next", () => {
    const response = redirectOf(ensureAuthenticated(requestEvent("/reports?tab=open", SIGNED_OUT)));
    expect(response.status).toBe(303);
    expect(response.headers.get("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("puts the sign-in options on the redirect, the same URL signIn() builds", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/reports", SIGNED_OUT), {
        accountName: "ada@example.com",
        flowPurpose: "register",
        teamId: "team-1",
      }),
    );
    expect(response.headers.get("location")).toBe(
      "/login?account_name=ada%40example.com&flow_purpose=register&team_id=team-1&next=%2Freports",
    );
  });

  it("defaults to the loginPath of the middleware", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, false, false, "/sign-in")),
    );
    expect(response.headers.get("location")).toBe("/sign-in?next=%2Freports");
  });

  it("puts the pageUrl option in next instead of the request URL", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "/reports?tab=open",
      }),
    );
    expect(response.headers.get("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("ignores the basePath option when it looks for the sign-in page", () => {
    expect(() => {
      return ensureAuthenticated(requestEvent("/app/login", SIGNED_OUT), { basePath: "/app" });
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_ENSURE_LOGIN_BEHIND_GUARD" }));
  });

  it("does not take a longer path for the basePath", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/application/login", SIGNED_OUT), { basePath: "/app" }),
    );
    expect(response.headers.get("location")).toBe("/login?next=%2Fapplication%2Flogin");
  });

  it("refuses a pageUrl that is not an http or https URL for a signed-in visitor", () => {
    expect(() => {
      return ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_IN), {
        pageUrl: "javascript:alert(1)",
      });
    }).toThrow("pageUrl must be");
  });

  it("sends a signed-out visitor to a loginPath with non-Latin characters", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/reports", SIGNED_OUT), { loginPath: "/登录" }),
    );
    expect(response.headers.get("location")).toBe("/%E7%99%BB%E5%BD%95?next=%2Freports");
  });

  it("puts a pageUrl with non-Latin characters in next", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "/报告?标签=打开",
      }),
    );
    expect(response.headers.get("location")).toBe(
      "/login?next=%2F%25E6%258A%25A5%25E5%2591%258A%3F%25E6%25A0%2587%25E7%25AD%25BE%3D%25E6%2589%2593%25E5%25BC%2580",
    );
  });

  it("refuses a pageUrl that is not an http or https URL", () => {
    expect(() => {
      return ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "javascript:alert(1)",
      });
    }).toThrow("pageUrl must be");
  });

  it("throws on a prerendered page", () => {
    expect(() => {
      return ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, false, true));
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_ENSURE_PRERENDERED" }));
  });

  it("uses only the path and query of the pageUrl option", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "https://other.example/reports?tab=open",
      }),
    );
    expect(response.headers.get("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("does not redirect when the session could not be judged", () => {
    const response = redirectOf(ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, true)));
    expect(response.status).toBe(503);
  });
});

describe("ensureUnauthenticated", () => {
  it("sends a signed-in visitor to redirectTo", () => {
    const response = redirectOf(
      ensureUnauthenticated(requestEvent("/login", SIGNED_IN), { redirectTo: "/home" }),
    );
    expect(response.status).toBe(303);
    expect(response.headers.get("location")).toBe("/home");
  });

  it("leaves a signed-out visitor on the page", () => {
    expect(ensureUnauthenticated(requestEvent("/login", SIGNED_OUT))).toBeUndefined();
  });

  it("stays when the pageUrl option carries a pending sign-in", () => {
    expect(
      ensureUnauthenticated(requestEvent("/login", SIGNED_IN), { pageUrl: "/login?flow=abc" }),
    ).toBeUndefined();
  });
});
