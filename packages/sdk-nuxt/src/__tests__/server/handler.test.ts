import { createApp, toWebHandler } from "h3";
import { afterEach, describe, expect, it, vi } from "vitest";

import { middlewareOptions } from "../../runtime/server/handler";

/** The options a module that was given none stores: Nitro fills each with "". */
const UNSET_BY_NITRO = {
  ignoredRoutes: "",
  allowedAlgorithms: "",
  allowedTokenTypes: "",
  audience: "",
  clockSkewMs: "",
  jwksTimeoutMs: "",
  proxyTimeoutMs: "",
  opaqueTokenTimeoutMs: "",
};

/**
 * Builds the server handler the module registers, against the given
 * `runtimeConfig.zitadel`. The handler reads its options when it is imported,
 * so each call imports it afresh after setting the config.
 */
async function moduleHandler(
  zitadel: Record<string, unknown>,
  rest: Record<string, unknown> = {},
): Promise<ReturnType<typeof toWebHandler>> {
  vi.resetModules();
  const { setRuntimeConfig } = await import("../stubs/nuxt-imports");
  setRuntimeConfig({ zitadel, ...rest });
  const { default: handler } = await import("../../runtime/server/handler");
  const app = createApp();
  app.use(handler);
  return toWebHandler(app);
}

describe("module server handler", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
  });

  it("proxies to the ZITADEL_URL the server runs with when the build fixed no URL", async () => {
    vi.stubEnv("ZITADEL_URL", "http://runtime.test");
    const upstream = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", upstream);
    const handle = await moduleHandler({ url: "" });

    await handle(new Request("http://localhost:3000/__nextgen/flows"));

    expect(upstream).toHaveBeenCalledWith("http://runtime.test/flows", expect.anything());
  });

  it("sends the ZITADEL_PROJECT_SECRET the server runs with on the session exchange", async () => {
    vi.stubEnv("ZITADEL_PROJECT_SECRET", "sk_runtime");
    const upstream = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", upstream);
    const handle = await moduleHandler({ url: "http://zitadel.test", projectSecret: "" });

    await handle(
      new Request("http://localhost:3000/__nextgen/api/v1/projects/proj_test/sessions/exchange", {
        method: "POST",
      }),
    );

    const init = upstream.mock.calls[0]?.[1] as RequestInit;
    expect((init.headers as Headers).get("authorization")).toBe("Bearer sk_runtime");
  });

  it("proxies the proxyPath the module configured", async () => {
    const upstream = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", upstream);
    const handle = await moduleHandler({ url: "http://zitadel.test", proxyPath: "/auth" });

    const res = await handle(new Request("http://localhost:3000/auth/flows?step=1"));

    expect(res.status).toBe(200);
    expect(upstream).toHaveBeenCalledWith("http://zitadel.test/flows?step=1", expect.anything());
  });

  it("leaves /__nextgen alone when another prefix is configured", async () => {
    const upstream = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", upstream);
    const handle = await moduleHandler({ url: "http://zitadel.test", proxyPath: "/auth" });

    await handle(new Request("http://localhost:3000/__nextgen/flows"));

    expect(upstream).not.toHaveBeenCalled();
  });

  it("proxies /__nextgen when no proxyPath is configured", async () => {
    const upstream = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", upstream);
    const handle = await moduleHandler({ url: "http://zitadel.test" });

    await handle(new Request("http://localhost:3000/__nextgen/flows"));

    expect(upstream).toHaveBeenCalledWith("http://zitadel.test/flows", expect.anything());
  });

  it("skips the ignoredRoutes the module configured", async () => {
    const handle = await moduleHandler({
      url: "http://zitadel.test",
      protectedRoutes: ["/admin*"],
      ignoredRoutes: ["/admin/health"],
    });

    expect((await handle(new Request("http://localhost:3000/admin"))).status).toBe(302);
    expect((await handle(new Request("http://localhost:3000/admin/health"))).status).not.toBe(302);
  });

  it("keeps the default proxy timeout when Nitro stored the unset options as empty strings", async () => {
    // Like a real fetch, fail once the request's signal has aborted: a timeout
    // of "" would abort it at once.
    vi.stubGlobal(
      "fetch",
      vi.fn(async (_url: string, init: RequestInit) => {
        await new Promise((resolve) => setTimeout(resolve, 20));
        if (init.signal?.aborted) {
          throw init.signal.reason;
        }
        return new Response("{}", { status: 200 });
      }),
    );
    const handle = await moduleHandler({ url: "http://zitadel.test", ...UNSET_BY_NITRO });

    const res = await handle(new Request("http://localhost:3000/__nextgen/flows"));

    expect(res.status).toBe(200);
  });
});

describe("middlewareOptions", () => {
  it("passes on every option the module stored", () => {
    expect(
      middlewareOptions({
        url: "http://zitadel.test",
        projectId: "proj_app",
        proxyPath: "/auth",
        loginPath: "/sign-in",
        protectedRoutes: ["/admin*"],
        ignoredRoutes: ["/health"],
        allowedAlgorithms: ["ES256"],
        allowedTokenTypes: [],
        audience: ["api", "web"],
        clockSkewMs: 1000,
        jwksTimeoutMs: 2000,
        proxyTimeoutMs: 3000,
        opaqueTokenTimeoutMs: 4000,
      }),
    ).toEqual({
      url: "http://zitadel.test",
      projectId: "proj_app",
      proxyPath: "/auth",
      loginPath: "/sign-in",
      protectedRoutes: ["/admin*"],
      ignoredRoutes: ["/health"],
      allowedAlgorithms: ["ES256"],
      allowedTokenTypes: [],
      audience: ["api", "web"],
      clockSkewMs: 1000,
      jwksTimeoutMs: 2000,
      proxyTimeoutMs: 3000,
      opaqueTokenTimeoutMs: 4000,
    });
  });

  // The widgets sign users in to the public project id, so sessions are held
  // to it when the module stored no server-side project.
  it.each([
    ["the stored project", { projectId: "proj_server" }, "proj_server"],
    ["the public project id", { projectId: "" }, "proj_public"],
    ["a stored project that Nuxt parsed to a number", { projectId: 123456 }, "123456"],
  ])("holds sessions to %s", (_label, zitadel, expected) => {
    expect(middlewareOptions(zitadel, { zitadelProjectId: "proj_public" }).projectId).toBe(
      expected,
    );
  });

  it("holds sessions to a public project id that Nuxt parsed to a number", () => {
    expect(middlewareOptions({}, { zitadelProjectId: 123456 }).projectId).toBe("123456");
  });

  it("leaves the options Nitro stored as empty strings to the middleware's defaults", () => {
    const options = middlewareOptions({ url: "http://zitadel.test", ...UNSET_BY_NITRO });

    for (const key of Object.keys(UNSET_BY_NITRO)) {
      expect(options).toHaveProperty(key, undefined);
    }
  });

  it("reads values that environment overrides deliver as a single string or the wrong type", () => {
    // NUXT_ZITADEL_AUDIENCE=api arrives as "api"; =5s as the string "5s".
    const options = middlewareOptions({
      audience: "api",
      protectedRoutes: "/admin",
      clockSkewMs: "5s",
    });

    expect(options.audience).toEqual(["api"]);
    expect(options.protectedRoutes).toEqual(["/admin"]);
    expect(options.clockSkewMs).toBeUndefined();
  });

  it.each([
    ["/a,/b", ["/a", "/b"]],
    [" /a , /b ,, ", ["/a", "/b"]],
    ["/admin*", ["/admin*"]],
    [",", undefined],
  ])("splits the plain string %j on commas into %j", (value, expected) => {
    expect(middlewareOptions({ protectedRoutes: value }).protectedRoutes).toEqual(expected ?? []);
    expect(middlewareOptions({ ignoredRoutes: value }).ignoredRoutes).toEqual(expected);
  });

  it("keeps a list of routes as it is", () => {
    const routes = ["/a,b", "/c"];

    expect(middlewareOptions({ protectedRoutes: routes }).protectedRoutes).toEqual(routes);
  });

  it("reads the sign-in options of the runtime configuration and drops the empty ones", () => {
    expect(
      middlewareOptions({
        signInOptions: { accountName: "", flowPurpose: "register", teamId: "team-1" },
      }).signInOptions,
    ).toEqual({ flowPurpose: "register", teamId: "team-1" });
  });

  it("turns a number that Nitro parsed from an environment override back into its digits", () => {
    expect(
      middlewareOptions({ signInOptions: { accountName: 123456, teamId: 7 } }).signInOptions,
    ).toEqual({ accountName: "123456", teamId: "7" });
  });

  it("drops a number too large to hold exactly", () => {
    expect(middlewareOptions({ signInOptions: { teamId: 2 ** 60 } }).signInOptions).toBeUndefined();
  });

  it.each([
    ["nothing", undefined],
    ["empty strings", { accountName: "", flowPurpose: "", teamId: "" }],
    ["a value that is not an object", "team-1"],
  ])("reads %s as no sign-in options", (_name, value) => {
    expect(middlewareOptions({ signInOptions: value }).signInOptions).toBeUndefined();
  });

  it("refuses to start when only the running server's environment has an old name", async () => {
    vi.stubEnv("NUXT_NEXTGEN_PROTECTED_ROUTES", '["/admin*"]');

    await expect(moduleHandler({})).rejects.toThrow(
      "NUXT_NEXTGEN_PROTECTED_ROUTES is now NUXT_ZITADEL_PROTECTED_ROUTES",
    );
  });

  it.each([
    [
      "runtimeConfig.nextgen",
      { nextgen: {} },
      "runtimeConfig.nextgen is now runtimeConfig.zitadel",
    ],
    [
      "runtimeConfig.public.nextgenProxyPath",
      { public: { nextgenProxyPath: "/auth" } },
      "runtimeConfig.public.nextgenProxyPath is now runtimeConfig.public.zitadelProxyPath",
    ],
    [
      "runtimeConfig.public.nextgenApiBase",
      { public: { nextgenApiBase: "/auth" } },
      "runtimeConfig.public.nextgenApiBase is now runtimeConfig.public.zitadelApiBase",
    ],
  ])("refuses to start with %s in the runtime config", async (_label, rest, problem) => {
    await expect(moduleHandler({}, rest)).rejects.toThrow(problem);
  });
});
