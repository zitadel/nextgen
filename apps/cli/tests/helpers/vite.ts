import { writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { join } from "node:path";

import { onTestFinished, vi } from "vitest";
import { createServer, type InlineConfig, type ProxyOptions } from "vite";

import { scratchDir } from "@tests/fixtures/scratch";

/** The dev server of a generated app, running in this process. */
export interface DevApp {
  /** Where the browser opens the app: `http://localhost:<port>`. */
  readonly origin: string;
  /**
   * Stops the dev server. The test's end does the same, and removes the app
   * directory, so a test that needs the server gone sooner is the only one to call it.
   */
  close(): Promise<void>;
}

/**
 * What stands in for `.env.local`: values set in the environment, and only
 * while the proxy is being built.
 */
export type AppEnv = Readonly<Record<string, string>>;

const requireHere = createRequire(import.meta.url);

/**
 * Serves a generated `proxy.conf.cjs` on Vite's dev server, which `ng serve`
 * builds on when `angular.json` points its `proxyConfig` at the file.
 */
export async function aProxyConfApp(proxyConf: string, env: AppEnv): Promise<DevApp> {
  const dir = await scratchDir("zitadel-ng-");
  await writeFile(join(dir, "proxy.conf.cjs"), proxyConf);
  return serve(dir, env, () => ({
    configFile: false,
    server: { proxy: requireHere(join(dir, "proxy.conf.cjs")) as Record<string, ProxyOptions> },
  }));
}

/**
 * Sets `env` in the process environment for the test, returning what it replaced.
 *
 * @param env - The variables to set.
 * @returns The values the variables had, to put back with {@link restore}.
 */
function applied(env: AppEnv): Record<string, string | undefined> {
  const previous = Object.fromEntries(Object.keys(env).map((name) => [name, process.env[name]]));
  for (const [name, value] of Object.entries(env)) {
    vi.stubEnv(name, value);
  }
  return previous;
}

/**
 * Starts Vite's dev server on a port the OS picks, in `dir`, with `env` set while it is built. The
 * server is stopped when the test ends.
 *
 * @param dir - The app directory, which is also the working directory while the server is built.
 * @param env - The variables to set while the server is built.
 * @param config - The Vite configuration to serve.
 * @returns The running app.
 * @throws Error when the server does not listen on a TCP port.
 */
async function serve(dir: string, env: AppEnv, config: () => InlineConfig): Promise<DevApp> {
  const previous = applied(env);
  const cwd = process.cwd();
  process.chdir(dir);
  try {
    const inline = config();
    const server = await createServer({
      ...inline,
      root: dir,
      logLevel: "silent",
      clearScreen: false,
      // The OS picks the port: the config's own strictPort pin would collide
      // across test files running in parallel.
      server: { ...inline.server, port: 0, watch: null },
    });
    onTestFinished(() => {
      return server.close();
    });
    await server.listen();
    const address = server.httpServer?.address();
    if (!address || typeof address === "string") {
      throw new Error("the Vite dev server did not listen on a TCP port");
    }
    return {
      origin: `http://localhost:${address.port}`,
      async close() {
        await server.close();
      },
    };
  } finally {
    process.chdir(cwd);
    restore(previous);
  }
}

/**
 * Puts back the environment variables a run set, as they were before it.
 *
 * @param previous - What {@link applied} returned.
 */
function restore(previous: Readonly<Record<string, string | undefined>>): void {
  for (const [name, value] of Object.entries(previous)) {
    vi.stubEnv(name, value);
  }
}
