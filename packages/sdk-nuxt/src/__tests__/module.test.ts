import type { Nuxt } from "@nuxt/schema";
import { existsSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { addPlugin, addTypeTemplate, extendViteConfig } from "@nuxt/kit";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import zitadelModule from "../module";

// These register the plugin, server handler, composables and Vite config on a
// running Nuxt; the tests only read what the module hands them.
vi.mock("@nuxt/kit", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@nuxt/kit")>()),
  addPlugin: vi.fn(),
  addServerHandler: vi.fn(),
  addImportsDir: vi.fn(),
  addTypeTemplate: vi.fn(),
  extendViteConfig: vi.fn(),
}));

interface ModuleRuntimeConfig {
  zitadel: Record<string, unknown>;
  public: Record<string, unknown>;
}

let rootDir: string;

beforeEach(() => {
  rootDir = mkdtempSync(join(tmpdir(), "sdk-nuxt-module-"));
  for (const name of ["ZITADEL_URL", "ZITADEL_PROJECT_SECRET", "NUXT_PUBLIC_ZITADEL_PROJECT_ID"]) {
    vi.stubEnv(name, undefined);
  }
});

afterEach(() => {
  vi.unstubAllEnvs();
  rmSync(rootDir, { recursive: true, force: true });
});

/** Installs the module into a minimal Nuxt and returns the runtime config it wrote. */
async function install(
  app: {
    zitadel?: Record<string, unknown>;
    nextgen?: Record<string, unknown>;
    privateRuntimeConfig?: Record<string, unknown>;
    publicRuntimeConfig?: Record<string, unknown>;
    envLocal?: string;
    dev?: boolean;
  } = {},
): Promise<ModuleRuntimeConfig> {
  if (app.envLocal !== undefined) {
    writeFileSync(join(rootDir, ".env.local"), app.envLocal);
  }
  const runtimeConfig = { ...app.privateRuntimeConfig, public: { ...app.publicRuntimeConfig } };
  const nuxt = {
    options: {
      rootDir,
      dev: app.dev ?? false,
      zitadel: app.zitadel ?? {},
      ...(app.nextgen === undefined ? {} : { nextgen: app.nextgen }),
      runtimeConfig,
    },
  };
  await zitadelModule({}, nuxt as unknown as Nuxt);
  return runtimeConfig as unknown as ModuleRuntimeConfig;
}

describe("@zitadel/sdk-nuxt module", () => {
  describe("an app that still uses the old nextgen names", () => {
    it("refuses the old `nextgen` key in nuxt.config.ts instead of ignoring protectedRoutes", async () => {
      await expect(install({ nextgen: { protectedRoutes: ["/admin"] } })).rejects.toThrow(
        "the `nextgen` key in nuxt.config.ts is now `zitadel`",
      );
    });

    it("refuses a NUXT_NEXTGEN_* variable and names its replacement", async () => {
      vi.stubEnv("NUXT_NEXTGEN_PROTECTED_ROUTES", "/admin");

      await expect(install()).rejects.toThrow(
        "NUXT_NEXTGEN_PROTECTED_ROUTES is now NUXT_ZITADEL_PROTECTED_ROUTES",
      );
    });

    it("refuses a NUXT_PUBLIC_NEXTGEN_* variable and names its replacement", async () => {
      vi.stubEnv("NUXT_PUBLIC_NEXTGEN_PROXY_PATH", "/auth");

      await expect(install()).rejects.toThrow(
        "NUXT_PUBLIC_NEXTGEN_PROXY_PATH is now NUXT_PUBLIC_ZITADEL_PROXY_PATH",
      );
    });

    it("refuses the old private runtimeConfig.nextgen object", async () => {
      await expect(
        install({ privateRuntimeConfig: { nextgen: { protectedRoutes: ["/admin"] } } }),
      ).rejects.toThrow("runtimeConfig.nextgen is now runtimeConfig.zitadel");
    });

    it("refuses the old public runtime settings", async () => {
      await expect(install({ publicRuntimeConfig: { nextgenProxyPath: "/auth" } })).rejects.toThrow(
        "runtimeConfig.public.nextgenProxyPath is now runtimeConfig.public.zitadelProxyPath",
      );
      await expect(install({ publicRuntimeConfig: { nextgenApiBase: "/auth" } })).rejects.toThrow(
        "runtimeConfig.public.nextgenApiBase is now runtimeConfig.public.zitadelApiBase",
      );
    });

    it("installs when the app uses the new names", async () => {
      await expect(install({ zitadel: { protectedRoutes: ["/admin"] } })).resolves.toBeDefined();
    });
  });

  it("hands a custom proxyPath to the server middleware and to the widgets", async () => {
    const runtime = await install({ zitadel: { proxyPath: "/auth" } });

    expect(runtime.zitadel.proxyPath).toBe("/auth");
    expect(runtime.public.zitadelProxyPath).toBe("/auth");
  });

  it("loads the widget elements in the browser only", async () => {
    await install();

    expect(addPlugin).toHaveBeenCalledWith({
      src: expect.stringMatching(/runtime[\\/]components\.client$/),
      mode: "client",
    });
  });

  // Nuxt lists the plugins in a virtual module, where the dev server's startup
  // scan stops, so the widget's dependencies are pre-bundled only if the scan
  // starts at the plugin as well.
  it("adds the widget plugin to the dev server's dependency scan", async () => {
    vi.mocked(extendViteConfig).mockClear();
    await install({ dev: true });

    const [extend] = vi.mocked(extendViteConfig).mock.calls[0] ?? [];
    const config: { optimizeDeps: { entries?: string | string[] } } = {
      optimizeDeps: { entries: "app/entry.ts" },
    };
    extend?.(config);

    const [appEntry, pluginEntry] = [config.optimizeDeps.entries ?? []].flat();
    expect(appEntry).toBe("app/entry.ts");
    expect(pluginEntry).toMatch(/runtime[\\/]components\.client\.[jt]s$/);
    // Vite drops an entry that names no file.
    expect(existsSync(String(pluginEntry))).toBe(true);
  });

  // Only the dev server pre-bundles dependencies.
  it("leaves the Vite config of a production build alone", async () => {
    vi.mocked(extendViteConfig).mockClear();
    await install();

    expect(extendViteConfig).not.toHaveBeenCalled();
  });

  it("types the business locales the client plugin provides", async () => {
    await install();

    const [template] = vi.mocked(addTypeTemplate).mock.calls[0] ?? [];
    expect(template?.filename).toBe("types/zitadel-business-locales.d.ts");
    const contents = String(
      (template as { getContents: (data: unknown) => string }).getContents({}),
    );
    expect(contents).toContain("$zitadelBusinessLocales: ZitadelBusinessLocales");
    expect(contents).toContain('declare module "#app"');
    // The app does not install @zitadel/components, so the types must not import it.
    expect(contents).not.toContain("@zitadel/components");
  });

  // The widget packages load in the browser (client-only plugin) or run as
  // plain ESM from node_modules on the server, so an app needs no
  // `build.transpile` entry for them; the module adds none and leaves the
  // app's own list alone.
  it("adds no build.transpile entries of its own", async () => {
    const build = { transpile: ["my-lib"] };
    const nuxt = {
      options: { rootDir, dev: false, zitadel: {}, runtimeConfig: { public: {} }, build },
    };

    await zitadelModule({}, nuxt as unknown as Nuxt);

    expect(build.transpile).toEqual(["my-lib"]);
  });

  it("hands every middleware option to the server middleware", async () => {
    const options = {
      ignoredRoutes: ["/health"],
      allowedAlgorithms: ["ES256"],
      allowedTokenTypes: [],
      audience: "api",
      clockSkewMs: 1000,
      jwksTimeoutMs: 2000,
      proxyTimeoutMs: 3000,
      opaqueTokenTimeoutMs: 4000,
    };

    const runtime = await install({ zitadel: options });

    expect(runtime.zitadel).toMatchObject(options);
  });

  it("declares the options it was not given, so NUXT_ZITADEL_* can set them at runtime", async () => {
    const runtime = await install();

    // Nitro only applies an environment override to a key that exists.
    expect(runtime.zitadel).toHaveProperty("audience", undefined);
    expect(runtime.zitadel).toHaveProperty("ignoredRoutes", undefined);
    expect(runtime.zitadel).toHaveProperty("proxyTimeoutMs", undefined);
  });

  it("defaults to the local server and the /__nextgen prefix", async () => {
    const runtime = await install();

    expect(runtime.zitadel.url).toBe("");
    expect(runtime.zitadel.proxyPath).toBe("/__nextgen");
    expect(runtime.zitadel.projectSecret).toBe("");
    expect(runtime.public.zitadelProjectId).toBe("");
  });

  it("reads the project id from .env.local", async () => {
    const runtime = await install({ envLocal: "NUXT_PUBLIC_ZITADEL_PROJECT_ID=proj_local\n" });

    expect(runtime.public.zitadelProjectId).toBe("proj_local");
  });

  // A build must not pin the project sessions are held to: the public project
  // id (NUXT_PUBLIC_ZITADEL_PROJECT_ID at runtime) decides unless the app names
  // one, and the runtime ZITADEL_PROJECT_ID is the last fallback.
  it("leaves the session project to runtime unless nuxt.config names one", async () => {
    vi.stubEnv("ZITADEL_PROJECT_ID", "proj_build_env");

    const unnamed = await install({ envLocal: "ZITADEL_PROJECT_ID=proj_local\n" });
    const named = await install({ zitadel: { projectId: "proj_config" } });

    expect(unnamed.zitadel).toHaveProperty("projectId", undefined);
    expect(named.zitadel.projectId).toBe("proj_config");
  });

  it("reads the release a build requests from NUXT_PUBLIC_ZITADEL_RELEASE", async () => {
    vi.stubEnv("NUXT_PUBLIC_ZITADEL_RELEASE", "rel_env");

    const runtime = await install();

    expect(runtime.public.zitadelRelease).toBe("rel_env");
  });

  it("hands the release set in nuxt.config to the widgets too", async () => {
    const runtime = await install({ zitadel: { release: "rel_config" } });

    expect(runtime.public.zitadelRelease).toBe("rel_config");
  });

  it("leaves the release empty, for runtime to fill, when nothing sets it", async () => {
    const runtime = await install();

    expect(runtime.public.zitadelRelease).toBe("");
  });

  it("prefers the environment over .env.local for the project id", async () => {
    vi.stubEnv("NUXT_PUBLIC_ZITADEL_PROJECT_ID", "proj_env");

    const runtime = await install({ envLocal: "NUXT_PUBLIC_ZITADEL_PROJECT_ID=proj_local\n" });

    expect(runtime.public.zitadelProjectId).toBe("proj_env");
  });

  // `nuxt build` writes the runtime config into `.output/`, so whatever the
  // module puts there ends up on disk and can no longer change per deployment.
  describe("in a production build", () => {
    it("does not bake ZITADEL_PROJECT_SECRET from the environment into the runtime config", async () => {
      vi.stubEnv("ZITADEL_PROJECT_SECRET", "sk_env");

      const runtime = await install();

      expect(runtime.zitadel.projectSecret).toBe("");
      expect(JSON.stringify(runtime)).not.toContain("sk_env");
    });

    it("does not bake ZITADEL_PROJECT_SECRET from .env.local into the runtime config", async () => {
      const runtime = await install({ envLocal: "ZITADEL_PROJECT_SECRET=sk_local\n" });

      expect(runtime.zitadel.projectSecret).toBe("");
      expect(JSON.stringify(runtime)).not.toContain("sk_local");
    });

    it("does not bake ZITADEL_URL from the environment or .env.local into the runtime config", async () => {
      vi.stubEnv("ZITADEL_URL", "https://env.example");

      const runtime = await install({ envLocal: "ZITADEL_URL=https://zitadel.example\n" });

      expect(runtime.zitadel.url).toBe("");
    });

    it("keeps no secret in the public runtime config", async () => {
      vi.stubEnv("ZITADEL_PROJECT_SECRET", "sk_env");

      const runtime = await install();

      expect(JSON.stringify(runtime.public)).not.toContain("sk_env");
    });
  });

  // `nuxt dev` writes no build output, and its server does not see
  // `.env.local`, so the module hands it the values.
  describe("in nuxt dev", () => {
    it("reads the URL and the secret from .env.local", async () => {
      const runtime = await install({
        dev: true,
        envLocal: "ZITADEL_URL=https://zitadel.example\nZITADEL_PROJECT_SECRET=sk_local\n",
      });

      expect(runtime.zitadel.url).toBe("https://zitadel.example");
      expect(runtime.zitadel.projectSecret).toBe("sk_local");
    });

    it("prefers the environment over .env.local", async () => {
      vi.stubEnv("ZITADEL_URL", "https://env.example");
      vi.stubEnv("ZITADEL_PROJECT_SECRET", "sk_env");

      const runtime = await install({
        dev: true,
        envLocal: "ZITADEL_URL=https://zitadel.example\nZITADEL_PROJECT_SECRET=sk_local\n",
      });

      expect(runtime.zitadel.url).toBe("https://env.example");
      expect(runtime.zitadel.projectSecret).toBe("sk_env");
    });
  });

  it("keeps a URL and a project id set in nuxt.config", async () => {
    vi.stubEnv("ZITADEL_URL", "https://env.example");

    const runtime = await install({
      zitadel: { url: "https://config.example" },
      publicRuntimeConfig: { zitadelProjectId: "proj_config" },
      envLocal: "NUXT_PUBLIC_ZITADEL_PROJECT_ID=proj_local\n",
    });

    expect(runtime.zitadel.url).toBe("https://config.example");
    expect(runtime.public.zitadelProjectId).toBe("proj_config");
  });

  it("parses .env.local like dotenv", async () => {
    const runtime = await install({
      dev: true,
      envLocal: [
        "# written by zitadel setup",
        "ZITADEL_URL=",
        "export NUXT_PUBLIC_ZITADEL_PROJECT_ID='proj #1' # quoted",
        "ZITADEL_PROJECT_SECRET=sk_#1 # comment",
      ].join("\r\n"),
    });

    // An empty value counts as unset.
    expect(runtime.zitadel.url).toBe("");
    expect(runtime.public.zitadelProjectId).toBe("proj #1");
    expect(runtime.zitadel.projectSecret).toBe("sk_#1");
  });
});

// The module registers `runtime/components.client` from the published dist, so
// a build that leaves it out breaks every app that loads the module.
describe("client plugin", () => {
  it("ships the widget-loading plugin in the built runtime directory", () => {
    const built = join(import.meta.dirname, "../../dist/runtime");
    expect(existsSync(join(built, "components.client.js"))).toBe(true);
  });
});

// The module auto-imports `runtime/composables` from the published dist, so a
// composable the build leaves out is an undefined global in every app page
// (`useZitadelProject is not defined`). `@zitadel/sdk-nuxt#test` runs after the build.
describe("auto-imported composables", () => {
  const source = join(import.meta.dirname, "../runtime/composables");
  const built = join(import.meta.dirname, "../../dist/runtime/composables");

  it.each(readdirSync(source).filter((file) => file.endsWith(".ts")))(
    "ships %s in the built composables directory",
    (file) => {
      expect(existsSync(join(built, file.replace(/\.ts$/, ".js")))).toBe(true);
    },
  );

  // Nuxt types each auto-import as `typeof import("<dist>/…/useAuth")`; without
  // a declaration beside the `.js`, apps get `any`.
  it.each(readdirSync(source).filter((file) => file.endsWith(".ts")))(
    "ships a declaration for %s in the built composables directory",
    (file) => {
      expect(existsSync(join(built, file.replace(/\.ts$/, ".d.ts")))).toBe(true);
    },
  );
});
