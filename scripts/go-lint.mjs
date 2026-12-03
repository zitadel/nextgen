#!/usr/bin/env node
/**
 * The server's custom go/analysis checks: the server's `analyze` script
 * (`@zitadel/server#analyze`), one of the checks its `lint` runs. Its
 * JavaScript launcher (apps/server/bin) gets knip and Biome in
 * `@zitadel/server#lint:js`.
 *
 * `node scripts/go-lint.mjs [tags]`: tags, comma-separated, join every
 * configuration's own. The script names `noconsole`, so no run compiles the
 * console's build or waits for it.
 *
 * The analyzers (today egresslint, ADR 061) run directly rather than through
 * `go vet`, so the built-in vet analyzers keep running alongside (the `vet`
 * task). They run once per build configuration: the default set, then each
 * integration tag on its own, because the tagged files are invisible to the
 * default run and the tags cannot be combined (each lane defines its own
 * TestMain).
 */
import { fileURLToPath } from "node:url";

import { isDirectRun, run } from "./dev-process.mjs";
import { serverModuleRoot } from "./server-build.mjs";

const repoRoot = fileURLToPath(new URL("..", import.meta.url));
const moduleRoot = serverModuleRoot(repoRoot);
const INTEGRATION_TAGS = ["postgres_integration", "spanner_integration", "sqlite_integration"];

/**
 * The GOFLAGS of one analyzer pass: the caller's own flags, with `tags` joined
 * to any `-tags` among them. The go command lets a later `-tags` replace an
 * earlier one, so appending a second would drop the caller's tags.
 *
 * @param {string | undefined} callerFlags - The caller's GOFLAGS.
 * @param {readonly string[]} tags - The build tags the pass adds.
 * @returns {string} GOFLAGS for the pass.
 */
export function passFlags(callerFlags, tags) {
  const fields = (callerFlags ?? "").split(/\s+/).filter(Boolean);
  const isTags = (field) => /^--?tags=/.test(field);
  const callerTags = fields
    .filter(isTags)
    .flatMap((field) => field.slice(field.indexOf("=") + 1).split(","));
  const all = [...new Set([...callerTags, ...tags].filter(Boolean))];
  const others = fields.filter((field) => !isTags(field));
  return [...others, ...(all.length > 0 ? [`-tags=${all.join(",")}`] : [])].join(" ");
}

export async function main(tags = "") {
  const analyzers = ["run", "./tools/analyzers/cmd/analyzers", "./..."];
  const own = tags.split(",");
  const env = (tag) => ({ ...process.env, GOFLAGS: passFlags(process.env.GOFLAGS, [...own, tag]) });
  await run("go", analyzers, { cwd: moduleRoot, env: env("") });
  for (const tag of INTEGRATION_TAGS) {
    await run("go", analyzers, { cwd: moduleRoot, env: env(tag) });
  }
}

if (isDirectRun(import.meta.url)) {
  main(process.argv[2]).catch((error) => {
    console.error(error instanceof Error ? error.message : String(error));
    process.exit(typeof error?.code === "number" ? error.code : 1);
  });
}
