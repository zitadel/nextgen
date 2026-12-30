import { fileURLToPath } from "node:url";
import angular from "@analogjs/vite-plugin-angular";
import { recordServerBuild } from "@zitadel/vitest-config/server-build";
import { createServer, type ViteDevServer } from "vite";

import type * as ServerRender from "./server-render";

let server: Promise<ViteDevServer> | undefined;

/**
 * The Vite server that compiles the Angular server render, started on first use. Analog compiles
 * its whole program before the server answers, and until then the process answers no other browser
 * spec either, so the program holds the server render alone and not every spec.
 */
function serverBuild(): Promise<ViteDevServer> {
  server ??= createServer({
    configFile: false,
    logLevel: "silent",
    plugins: [
      angular({
        tsconfig: fileURLToPath(new URL("../../tsconfig.server-render.json", import.meta.url)),
      }),
    ],
    server: { middlewareMode: true, hmr: false, watch: null },
    appType: "custom",
  }).then(recordServerBuild);
  return server;
}

/**
 * Renders the template to a server document, for a browser spec to hydrate.
 *
 * @param template - The template to render.
 * @param bindings - The values the template binds, for a property or a callback with no attribute
 *   form.
 * @returns The rendered document.
 */
export async function renderServerMarkup(
  template: string,
  bindings: Readonly<Record<string, unknown>> = {},
): Promise<string> {
  const vite = await serverBuild();
  const { renderServer } = (await vite.ssrLoadModule("/src/__tests__/server-render.ts")) as {
    renderServer: typeof ServerRender.renderServer;
  };
  return renderServer(template, bindings);
}

/**
 * Runs a route guard in the server build, for a browser spec to assert on.
 *
 * @param guard - The guard to run, by name.
 * @returns `"rendered"` when the guard lets the route through, and otherwise the message it threw.
 */
export async function runGuardOnServer(guard: "signedIn" | "signedOut"): Promise<string> {
  const vite = await serverBuild();
  const { renderGuardedServer } = (await vite.ssrLoadModule("/src/__tests__/server-render.ts")) as {
    renderGuardedServer: typeof ServerRender.renderGuardedServer;
  };
  return renderGuardedServer(guard);
}

/**
 * Renders the routed application to a server document, for a browser spec to hydrate.
 *
 * @returns The rendered document.
 */
export async function renderRoutedMarkup(): Promise<string> {
  const vite = await serverBuild();
  const { renderRoutedServer } = (await vite.ssrLoadModule("/src/__tests__/server-render.ts")) as {
    renderRoutedServer: typeof ServerRender.renderRoutedServer;
  };
  return renderRoutedServer();
}
