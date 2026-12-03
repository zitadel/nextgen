#!/usr/bin/env node
/**
 * The server's custom go/analysis checks for one build configuration:
 * `node scripts/go-lint.mjs [tags]`, the server's `analyze:<configuration>`
 * scripts, which `@zitadel/server#analyze` groups. `tags` is a
 * comma-separated list, as `go vet -tags` takes it; the scripts name
 * `noconsole`, so the run compiles none of the console's build and waits
 * for none.
 *
 * The analyzers (today egresslint, ADR 061) are built once and run as
 * `go vet -vettool`, in place of vet's own analyzers, which the `vet` task
 * runs. Through go vet, every package's dependencies come from Go's build
 * cache and each package's result is cached, rather than the standalone
 * checker loading and type-checking the whole module again for every run.
 * They run once per build configuration, each a task of its own: the
 * default set (no tag) and each integration tag on its own, because the
 * tagged files are invisible to the default run and the tags cannot be
 * combined (each lane defines its own TestMain). The four run side by side
 * and share Go's build cache.
 */
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

import { isDirectRun, run } from "./dev-process.mjs";
import { serverModuleRoot } from "./server-build.mjs";

const repoRoot = fileURLToPath(new URL("..", import.meta.url));
const moduleRoot = serverModuleRoot(repoRoot);
const BUILD_TAGS = [
  "noconsole",
  "postgres_integration",
  "spanner_integration",
  "sqlite_integration",
];

export async function main(tags = "") {
  for (const tag of tags === "" ? [] : tags.split(",")) {
    if (!BUILD_TAGS.includes(tag)) {
      throw new Error(`unknown build tag ${tag}: expected some of ${BUILD_TAGS.join(", ")}`);
    }
  }
  const dir = await mkdtemp(join(tmpdir(), "zitadel-analyzers-"));
  try {
    const tool = join(dir, "analyzers");
    await run("go", ["build", "-o", tool, "./tools/analyzers/cmd/analyzers"], { cwd: moduleRoot });
    await run("go", ["vet", `-tags=${tags}`, `-vettool=${tool}`, "./..."], { cwd: moduleRoot });
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

if (isDirectRun(import.meta.url)) {
  main(process.argv[2]).catch((error) => {
    console.error(error instanceof Error ? error.message : String(error));
    process.exit(typeof error?.code === "number" ? error.code : 1);
  });
}
