import { recordServerBuild } from "@zitadel/vitest-config/server-build";
import { createServer, type ViteDevServer } from "vite";
import solid from "vite-plugin-solid";

/**
 * The props a hydration spec renders the server markup with.
 */
export interface ServerLoginProps {
  readonly project: { readonly projectId: string; readonly proxyPath: string };
  readonly purpose?: "login" | "register";
  readonly resumeFlowId?: string;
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
export async function loadServerLogin(): Promise<void> {
  await serverBuild();
}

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
  const sdk = (await vite.ssrLoadModule("/src/index.tsx")) as typeof import("./index");
  return web.renderToString(() => solidJs.createComponent(sdk.ZitadelLogin, props));
}
