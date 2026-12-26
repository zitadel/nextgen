import { svelte } from "@sveltejs/vite-plugin-svelte";
import { recordServerBuild } from "@zitadel/vitest-config/server-build";
import { createServer, type ViteDevServer } from "vite";

import type ZitadelLogin from "../lib/ZitadelLogin.svelte";

/**
 * The props a hydration spec renders the server markup with.
 */
export type ServerLoginProps = {
  readonly project: { readonly projectId: string; readonly proxyPath: string };
  readonly purpose?: "login" | "register";
  readonly resumeAttemptId?: string;
};

let server: Promise<ViteDevServer> | undefined;

/**
 * The Vite server that compiles the login for the server, started on first use. The browser
 * specs cannot compile it, so they ask for its markup through a browser command (vitest.config.ts).
 */
function serverBuild(): Promise<ViteDevServer> {
  server ??= createServer({
    configFile: false,
    logLevel: "silent",
    plugins: [svelte()],
    server: { middlewareMode: true, hmr: false, watch: null },
    appType: "custom",
    ssr: { external: ["@zitadel/components", "@zitadel/api"] },
  }).then(recordServerBuild);
  return server;
}

/**
 * Renders the login's server markup, as a server would send it to the browser.
 */
export async function renderServerLogin(props: Record<string, unknown>): Promise<string> {
  const vite = await serverBuild();
  const { render } = (await vite.ssrLoadModule("svelte/server")) as typeof import("svelte/server");
  const { default: Login } = (await vite.ssrLoadModule("/src/lib/ZitadelLogin.svelte")) as {
    default: typeof ZitadelLogin;
  };
  return render(Login, { props }).body;
}

/**
 * Renders the bind harness on the server, so the hydration spec starts from the markup a server
 * would send. The harness reads nothing on the server and stays `loading`.
 */
export async function renderBindHarness(): Promise<string> {
  const vite = await serverBuild();
  const { render } = (await vite.ssrLoadModule("svelte/server")) as typeof import("svelte/server");
  const { default: Harness } = (await vite.ssrLoadModule(
    "/src/__tests__/lib/hooks/BindHarness.svelte",
  )) as {
    default: unknown;
  };
  return render(Harness as Parameters<typeof render>[0], { props: {} }).body;
}
