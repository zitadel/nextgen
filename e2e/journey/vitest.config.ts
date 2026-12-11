import { defineConfig } from "vitest/config";

import { baseTest } from "@zitadel/vitest-config";

/**
 * Unit tests for this project's own harness scripts (`scripts/*.mjs`): port
 * allocation, tarball verification, runner option parsing, the framework list,
 * and app preparation. The Playwright journey suites under `src/` are a
 * separate runner (`e2e*` tasks) and are not selected here.
 */
export default defineConfig({
  // The task runs from the package root (e2e); pin the root to this
  // subfolder so the globs below resolve against journey/, not e2e/.
  root: import.meta.dirname,
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/e2e",
    environment: "node",
    include: ["scripts/**/*.test.mjs"],
    // The reports go to the package root, where the shared `test` task's
    // `outputs` expect them, not under this root.
    outputFile: { junit: "../test-output/vitest/junit.xml" },
    coverage: {
      ...baseTest.coverage,
      reportsDirectory: "../test-output/vitest/coverage",
      include: ["scripts/**/*.mjs"],
    },
  },
});
