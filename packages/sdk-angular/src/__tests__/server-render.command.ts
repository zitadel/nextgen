import { fileURLToPath } from "node:url";
import angular from "@analogjs/vite-plugin-angular";
import { recordServerBuild } from "@zitadel/vitest-config/server-build";
import { createServer, type ViteDevServer } from "vite";

import type * as ServerRender from "./server-render";

let server: Promise<ViteDevServer> | undefined;

/**
 * The Vite server that compiles the Angular server render, started on first use. Analog compiles
 * the components through the spec program, as the browser specs do.
 */
function serverBuild(): Promise<ViteDevServer> {
  server ??= createServer({
    configFile: false,
    logLevel: "silent",
    plugins: [
      angular({ tsconfig: fileURLToPath(new URL("../../tsconfig.spec.json", import.meta.url)) }),
    ],
    server: { middlewareMode: true, hmr: false, watch: null },
    appType: "custom",
  }).then(recordServerBuild);
  return server;
}

/**
 * Boots the server build, so a spec can wait for it before its tests start. Compiling the Angular
 * components takes longer than a single test's budget on a cold machine.
 */
export async function loadServerMarkup(): Promise<void> {
  await serverBuild();
}

/** Renders the template to a server document, for a browser spec to hydrate. */
export async function renderServerMarkup(template: string): Promise<string> {
  const vite = await serverBuild();
  const { renderServer } = (await vite.ssrLoadModule("/src/__tests__/server-render.ts")) as {
    renderServer: typeof ServerRender.renderServer;
  };
  return renderServer(template);
}
