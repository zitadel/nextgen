import { once } from "node:events";
import { MessageChannel, Worker } from "node:worker_threads";

import type { BrowserCommand } from "vitest/node";

/** The serializable props a spec renders a server login with. */
export interface ServerLoginProps {
  readonly project: { readonly projectId: string; readonly proxyPath: string };
  readonly purpose?: "login" | "register";
  readonly resumeAttemptId?: string;
}

let serverBuild: Promise<Worker> | undefined;

/**
 * The worker holding the login's server build, started on first use. Loading
 * the build is nearly all of a render's cost, so every render reuses it.
 */
function loadedServerBuild(): Promise<Worker> {
  serverBuild ??= (async () => {
    const worker = new Worker(new URL("./server-markup.worker.mjs", import.meta.url));
    // Never keep Vitest from exiting, even if no spec closes the worker.
    worker.unref();
    await once(worker, "message");
    return worker;
  })();
  return serverBuild;
}

/**
 * The HTML Qwik's server renderer sends for a login. The browser project cannot
 * run the server renderer (it needs Node), so a browser-side spec asks Vitest's
 * Node side for it through this command.
 */
export const renderServerLogin: BrowserCommand<[props: ServerLoginProps]> = async (
  _context,
  props,
) => {
  const { port1, port2 } = new MessageChannel();
  (await loadedServerBuild()).postMessage({ props, reply: port2 }, [port2]);
  const [{ html, error }] = await once(port1, "message");
  port1.close();
  if (error) {
    throw error;
  }
  return html;
};

/**
 * The HTML Qwik's server renderer sends for the bind harness, which renders `useBindResource` for the
 * session. The browser project asks Vitest's Node side for it through this command.
 */
export const renderBindHarness: BrowserCommand<[]> = async () => {
  const { port1, port2 } = new MessageChannel();
  (await loadedServerBuild()).postMessage({ props: { kind: "bind" }, reply: port2 }, [port2]);
  const [{ html, error }] = await once(port1, "message");
  port1.close();
  if (error) {
    throw error;
  }
  return html;
};

/**
 * The HTML Qwik's server renderer sends for both session components. The browser project asks
 * Vitest's Node side for it through this command.
 */
export const renderSessionComponents: BrowserCommand<[]> = async () => {
  const { port1, port2 } = new MessageChannel();
  (await loadedServerBuild()).postMessage({ props: { kind: "session-components" }, reply: port2 }, [
    port2,
  ]);
  const [{ html, error }] = await once(port1, "message");
  port1.close();
  if (error) {
    throw error;
  }
  return html;
};
