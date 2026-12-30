import { globSync, readFileSync } from "node:fs";
import { resolve } from "node:path";

/** The unit tests, relative to the package root. */
const UNIT_TESTS = "tests/unit/**/*.test.ts";

/**
 * The specs. They drive the built CLI, which `runCliForTest` hands its own
 * streams and environment for each run and gives back after, and they never
 * double a module of ours (tests/AGENTS.md), so they share a graph too.
 */
const SPECS = "tests/integration/**/*.spec.ts";

/**
 * What makes a test file need a module graph of its own. Mocking or resetting
 * a module changes what every later importer gets; a fake clock, a stubbed
 * global and the process's own streams, directory and exit code are state the
 * next file would inherit; and the terminal, clock and daemon fixtures and a
 * run of the built CLI drive that state. A file that names none of these runs
 * the same whichever files ran before it in the same worker.
 */
const NEEDS_ISOLATION =
  /vi\.(mock|doMock|hoisted|stubGlobal|useFakeTimers|resetModules)|terminal|clock|process\.(stdin|stdout|chdir|exitCode)|runCliForTest|runCommandForTest|printing\(|daemon/;

/**
 * The files that can share one module graph per worker: every spec, and every
 * unit test that matches nothing in {@link NEEDS_ISOLATION}.
 *
 * A fresh graph per file is most of what this suite costs: each file loads the
 * generated API and much of the CLI again before its first test, and a spec
 * the built CLI's bundle. These files load them once per worker instead.
 * Matching on the source is deliberately coarse, so a file that only names one
 * of the markers stays isolated; a file that starts to mock something moves
 * back on its own.
 *
 * @param root - The package root.
 * @returns Their paths, relative to `root`.
 */
export function sharedGraphTests(root: string): string[] {
  const units = globSync(UNIT_TESTS, { cwd: root }).filter((file) => {
    return !NEEDS_ISOLATION.test(readFileSync(resolve(root, file), "utf8"));
  });
  return [...globSync(SPECS, { cwd: root }), ...units].sort();
}
