import { readFileSync } from "node:fs";
import { join } from "node:path";

import { devices, type PlaywrightTestConfig } from "@playwright/test";
import { type AppEnvTemplate, withZitadel } from "@zitadel/testing/playwright";

/**
 * A fixture's `conformance` field in its package.json, its whole contract: the
 * framework it is an app of and its fixed ports.
 */
export interface FixtureSettings {
  framework: string;
  /** The app's dev-server port, and the kit's app origin. */
  appPort: number;
  /** The kit's Zitadel port in the lane. */
  zitadelPort: number;
}

export function readFixtureSettings(fixtureDir: string): FixtureSettings {
  const manifest = JSON.parse(readFileSync(join(fixtureDir, "package.json"), "utf8")) as {
    conformance?: FixtureSettings;
  };
  if (!manifest.conformance) {
    throw new Error(`${fixtureDir}/package.json has no "conformance" field`);
  }
  return manifest.conformance;
}

/** The repository root, where the source-built server binary lives. */
const workspaceRoot = join(import.meta.dirname, "..", "..", "..");

/**
 * The Playwright config of one fixture: the kit boots a fresh server and
 * project on the fixture's Zitadel port and runs the app's own `dev` script
 * on its app port, with the project's id, address and secret from `env`.
 * Nothing the fixture commits names a project: the env is all it gets.
 */
export function conformanceConfig(options: {
  configDir: string;
  env: AppEnvTemplate;
}): PlaywrightTestConfig {
  const { appPort, zitadelPort } = readFixtureSettings(options.configDir);
  const appOrigin = `http://localhost:${appPort}`;
  return {
    testDir: ".",
    testMatch: "conformance.spec.ts",
    timeout: 60_000,
    globalTimeout: 600_000,
    fullyParallel: false,
    workers: 1,
    // A fixture is served by a dev server, which pre-bundles the widget's dependencies on a
    // browser's first visit and reloads the page once it has. `warm-up.ts` makes that visit
    // before the first test, so the reload never lands mid-test.
    globalSetup: join(import.meta.dirname, "warm-up.ts"),
    // Absorbs any other flake: read the HTML report for tests marked flaky.
    retries: 1,
    forbidOnly: true,
    outputDir: "test-results",
    reporter: [["list"], ["html", { open: "never", outputFolder: "playwright-report" }]],
    use: {
      baseURL: appOrigin,
      actionTimeout: 15_000,
      navigationTimeout: 30_000,
      trace: "retain-on-failure",
    },
    projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
    ...withZitadel({
      configDir: options.configDir,
      port: zitadelPort,
      appOrigin,
      zitadel: {
        serverBinary:
          process.env.ZITADEL_SERVER_BINARY ?? join(workspaceRoot, "dist", "server", "nextgen"),
        serverBinaryHint: "run `turbo run build --filter=@zitadel/server` first.",
      },
      app: {
        command: ["corepack", "pnpm", "run", "dev"],
        cwd: options.configDir,
        readyPath: "/login",
        env: options.env,
      },
    }),
  };
}
