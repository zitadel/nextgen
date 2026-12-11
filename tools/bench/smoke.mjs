#!/usr/bin/env node
// Runs the harness smoke lane, `k6 x nextgen smoke`, against a server this
// script starts and stops. The harness never starts one (ADR 067): the lane's
// provisioning tool does, and here that is this wrapper, which `bench#smoke`
// runs after `bench#build` and `@zitadel/server#build`:
//
//   turbo run smoke --filter=bench
//
// The server is the current build (dist/server/nextgen) on a fresh temporary
// data dir: SQLite, migrated, the embedded console off, the log at warn
// without source locations and without the request stream. The facts the
// server does not report are declared to the harness here, by the one who
// started it. Exits with k6's code; the server's output is printed on failure.
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

import { startServer } from "../../scripts/smoke-server.mjs";

const benchDir = fileURLToPath(new URL(".", import.meta.url));
const work = mkdtempSync(join(tmpdir(), "nextgen-bench-smoke-"));
let server;
let code = 1;
try {
  server = await startServer({
    binary: join(benchDir, "..", "..", "dist", "server", "nextgen"),
    dataDir: join(work, "data"),
    env: {
      NEXTGEN_SERVER_CONSOLE_ENABLED: "false",
      NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT: "true",
      NEXTGEN_INSTRUMENTATION_LOG_LEVEL: "warn",
      NEXTGEN_INSTRUMENTATION_LOG_ADD_SOURCE: "false",
      NEXTGEN_INSTRUMENTATION_LOG_STREAMS: "runtime,ready",
    },
  });
  const k6 = spawnSync(
    join(benchDir, "dist", "k6"),
    [
      "x",
      "nextgen",
      "smoke",
      "--base",
      server.url,
      "--fixtures",
      "fixtures/local.json",
      "--declare",
      "dialect=sqlite",
      "--declare",
      `image_tag=${process.env.GITHUB_SHA || "dev"}`,
      "--declare",
      "replicas=1",
      "--declare",
      "log_level=warn",
    ],
    { cwd: benchDir, stdio: "inherit" },
  );
  code = k6.status ?? 1;
} catch (error) {
  console.error(error instanceof Error ? error.message : String(error));
} finally {
  if (server) {
    const { output } = await server.stop();
    if (code !== 0) process.stderr.write(output);
  }
  rmSync(work, { recursive: true, force: true });
}
process.exit(code);
