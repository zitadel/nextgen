import { recordServerBuild } from "@zitadel/vitest-config/server-build";
import { createServer, type ViteDevServer } from "vite";

import type { LoginEntryProps } from "./login-entry";

let server: Promise<ViteDevServer> | undefined;

/**
 * The Vite server that compiles the client entry for the server, started on first use. The browser
 * specs cannot render it, so they ask for its markup through a browser command (vitest.config.ts).
 */
function serverBuild(): Promise<ViteDevServer> {
  server ??= createServer({
    configFile: false,
    logLevel: "silent",
    server: { middlewareMode: true, hmr: false, watch: null },
    appType: "custom",
    ssr: { external: ["@zitadel/components", "@zitadel/api"] },
  }).then(recordServerBuild);
  return server;
}

/**
 * Renders the login entry's server markup. Node has no custom element registry, and the widget
 * module registers its elements on import, so a no-op registry stands in for the browser's.
 */
export async function renderServerLogin(props: LoginEntryProps): Promise<string> {
  const vite = await serverBuild();
  if (!("customElements" in globalThis)) {
    Object.defineProperty(globalThis, "customElements", {
      configurable: true,
      value: { define: () => {} },
    });
  }
  const component = await vite.ssrLoadModule("remix/component");
  const web = await vite.ssrLoadModule("remix/component/server");
  const entry = (await vite.ssrLoadModule(
    "/src/__tests__/login-entry.tsx",
  )) as typeof import("./login-entry");
  return web.renderToString(component.createElement(entry.LoginEntry, props));
}

/**
 * Renders the bind harness on the server, so the hydration spec starts from the markup a server
 * would send. The harness reads nothing on the server and stays `loading`.
 */
export async function renderBindHarness(): Promise<string> {
  const vite = await serverBuild();
  const component = await vite.ssrLoadModule("remix/component");
  const web = await vite.ssrLoadModule("remix/component/server");
  const harness = (await vite.ssrLoadModule(
    "/src/__tests__/hooks/bind-harness.tsx",
  )) as typeof import("./hooks/bind-harness");
  return web.renderToString(component.createElement(harness.BindHarness, {}));
}
