import { defineConfig } from "@playwright/test";

/**
 * The cells prototype end to end: deploy/cells's Compose stack (the platform
 * with eu1, us1 and the router) and one scenario per test in src/, over HTTP
 * and the CLI, with no browser. global-setup.ts brings the stack up and takes
 * it down; CELLS_E2E_REUSE=1 uses one already up and leaves it, and
 * CELLS_E2E_KEEP=1 leaves up the one it started. Run it with
 * `pnpm e2e:cells` from the repository root.
 */
const onGitHub = !!process.env.GITHUB_RUN_ID;

export default defineConfig({
  testDir: "./src",
  globalSetup: "./global-setup.ts",
  // One stack, and a scenario stops its platform: one test at a time.
  workers: 1,
  fullyParallel: false,
  forbidOnly: onGitHub,
  retries: 0,
  timeout: 120_000,
  // The first `up --build` builds the image (several minutes on a cold cache).
  globalTimeout: 1_800_000,
  expect: { timeout: 10_000 },
  outputDir: "test-results/cells",
  reporter: onGitHub ? [["list"], ["github"]] : "list",
});
