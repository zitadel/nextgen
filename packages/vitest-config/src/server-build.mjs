/**
 * The Vite servers that compile a framework's server build for the browser specs.
 *
 * A browser spec cannot compile a server build, so its command (vitest.config.ts) asks Node for
 * the markup. Each such server stays open until the run ends, which keeps Vitest from exiting, so
 * every one is recorded here and closed by {@link serverBuildSetup}'s teardown.
 *
 * The record lives on `globalThis`, because the config and the teardown load this module
 * separately and must still see the same servers.
 */

const RECORD = Symbol.for("@zitadel/vitest-config/server-builds");

/**
 * The servers recorded so far, shared by every copy of this module in the process.
 *
 * @returns {Set<{ close(): Promise<void> }>} The live servers.
 */
function recorded() {
  globalThis[RECORD] ??= new Set();
  return globalThis[RECORD];
}

/**
 * Records a server, so the teardown closes it.
 *
 * @template {{ close(): Promise<void> }} T
 * @param {T} server A Vite dev server created for a browser command.
 * @returns {T} The same server.
 */
export function recordServerBuild(server) {
  recorded().add(server);
  return server;
}

/**
 * Closes every recorded server, including one a command opened while an earlier close was still
 * running. Idempotent: a server that closed is forgotten, and one that refused to close stays
 * recorded so a later call can try it again.
 *
 * It never rejects. It runs as a Vitest teardown, where throwing would fail a run whose tests all
 * passed; a server that will not close keeps the process alive, which Vitest reports itself.
 *
 * @returns {Promise<void>} Resolves once every server that could close has closed.
 */
export async function closeServerBuilds() {
  for (let servers = [...recorded()]; servers.length > 0; servers = [...recorded()]) {
    const results = await Promise.allSettled(servers.map((server) => server.close()));
    const refused = servers.filter((_, at) => results[at].status === "rejected");
    for (const server of servers) {
      recorded().delete(server);
    }
    if (refused.length > 0) {
      for (const server of refused) {
        recorded().add(server);
      }
      return;
    }
  }
}

/**
 * The Vitest `globalSetup` that closes the servers when the run ends.
 *
 * @returns {() => Promise<void>} The teardown.
 */
export default function serverBuildSetup() {
  return () => closeServerBuilds();
}
