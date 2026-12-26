import { recordServerBuild } from "@zitadel/vitest-config/server-build";
import { createServer, type ViteDevServer } from "vite";
import solid from "vite-plugin-solid";

/**
 * The props a hydration spec renders the server markup with.
 */
export interface ServerLoginProps {
  readonly project: { readonly projectId: string; readonly proxyPath: string };
  readonly purpose?: "login" | "register";
  readonly resumeAttemptId?: string;
}

let server: Promise<ViteDevServer> | undefined;

/**
 * The Vite server that compiles the wrapper for the server, started on first use. The browser
 * specs cannot compile it, so they ask for its markup through a browser command (vitest.config.ts).
 */
function serverBuild(): Promise<ViteDevServer> {
  server ??= createServer({
    configFile: false,
    logLevel: "silent",
    plugins: [solid({ ssr: true })],
    server: { middlewareMode: true, hmr: false, watch: null },
    appType: "custom",
    ssr: { external: ["@zitadel/components", "@zitadel/api"] },
  }).then(recordServerBuild);
  return server;
}

/**
 * Renders the login's server markup. Node has no custom element registry, and the wrapper's
 * module registers its elements on import, so a no-op registry stands in for the browser's.
 */
export async function renderServerLogin(props: ServerLoginProps): Promise<string> {
  const vite = await serverBuild();
  if (!("customElements" in globalThis)) {
    Object.defineProperty(globalThis, "customElements", {
      configurable: true,
      value: { define: () => {} },
    });
  }
  const solidJs = (await vite.ssrLoadModule("solid-js")) as typeof import("solid-js");
  const web = (await vite.ssrLoadModule("solid-js/web")) as typeof import("solid-js/web");
  const sdk = (await vite.ssrLoadModule("/src/index.tsx")) as typeof import("../index");
  return web.renderToString(() => solidJs.createComponent(sdk.ZitadelLogin, props));
}

/**
 * Renders the bind harness on the server, so the hydration spec starts from the markup a server
 * would send. The harness reads nothing on the server and stays `loading`.
 */
export async function renderBindHarness(): Promise<string> {
  const vite = await serverBuild();
  if (!("customElements" in globalThis)) {
    Object.defineProperty(globalThis, "customElements", {
      configurable: true,
      value: { define: () => {} },
    });
  }
  const solidJs = (await vite.ssrLoadModule("solid-js")) as typeof import("solid-js");
  const web = (await vite.ssrLoadModule("solid-js/web")) as typeof import("solid-js/web");
  const harness = (await vite.ssrLoadModule(
    "/src/__tests__/hooks/bind-harness.tsx",
  )) as typeof import("./hooks/bind-harness");
  return web.renderToString(() => solidJs.createComponent(harness.BindHarness, {}));
}
