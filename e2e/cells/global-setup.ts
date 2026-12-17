import { compose, composeLoud, dataDir, stack, waitReady, wipeDataDir } from "./support/stack";

/**
 * Brings deploy/cells's Compose stack up from this checkout (`up --build`),
 * on empty data in deploy/cells/.data-e2e (not the .data of a stack started
 * by hand), waits for its bootstrap, and answers the teardown that takes it
 * down and deletes that data. CELLS_E2E_REUSE=1 uses a stack already up and
 * leaves it as it is; CELLS_E2E_KEEP=1 leaves up the stack this run started,
 * and its data.
 */
export default async function globalSetup(): Promise<(() => Promise<void>) | undefined> {
  if (process.env.CELLS_E2E_REUSE === "1") {
    await waitReady(`${stack.router}/api/v1/readyz`, 10_000).catch((error: Error) => {
      throw new Error(
        `CELLS_E2E_REUSE=1, but no stack answers: ${error.message}. Start it with pnpm cells:up`,
      );
    });
    return undefined;
  }
  const keep = process.env.CELLS_E2E_KEEP === "1";
  process.env.CELLS_DATA_DIR = dataDir;
  const down = async () => {
    if (keep) {
      console.log(`the cells stack stays up; its databases and state are in ${dataDir}`);
      return;
    }
    await composeLoud(["down", "--volumes", "--remove-orphans"]);
    await wipeDataDir();
  };
  // Never take down a stack this run did not start.
  const running = await compose(["ps", "--quiet"]);
  if (running.trim()) {
    throw new Error(
      "the cells stack is already up: set CELLS_E2E_REUSE=1 to test it, or stop it with docker compose -f deploy/cells/docker-compose.yaml down -v",
    );
  }
  try {
    await wipeDataDir();
    await composeLoud(["up", "--build", "--detach"]);
    await compose(["wait", "bootstrap"], 300_000);
    const exit = (await compose(["ps", "--all", "--format", "{{.ExitCode}}", "bootstrap"])).trim();
    if (exit !== "0") {
      throw new Error(`the bootstrap service exited with ${exit}`);
    }
    await waitReady(`${stack.router}/api/v1/readyz`);
  } catch (error) {
    const logs = await compose(["logs", "--no-color", "--tail", "40"]).catch(() => "");
    console.error(`the cells stack did not come up:\n${logs}`);
    await down().catch(() => undefined);
    throw error;
  }
  return down;
}
