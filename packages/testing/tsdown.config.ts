import { defineConfig } from "tsdown";

const entry = {
  index: "src/index.ts",
  playwright: "src/playwright.ts",
  // Executables behind the webServer entries that withZitadel() generates;
  // resolved as dist siblings of the playwright entry, not via exports.
  supervisor: "src/supervisor.ts",
  "app-runner": "src/app-runner.ts",
};

// The Vitest entry is ESM only: Vitest itself is ESM only and loads global
// setup and test modules through its own ESM runner, so no require() chain
// ever reaches it and the CJS build leaves it out.
// The outcome checks are ESM only as well: nothing loads them through
// Playwright's require() hook.
const esmEntry = {
  ...entry,
  vitest: "src/vitest.ts",
  outcomes: "src/outcomes/index.ts",
};

export default defineConfig([
  {
    entry: esmEntry,
    outDir: "dist",
    format: ["esm"],
    failOnWarn: true,
    tsconfig: "tsconfig.lib.json",
    dts: true,
    sourcemap: true,
    clean: true,
    target: "es2022",
    deps: {
      neverBundle: [
        "@zitadel/api",
        "@zitadel/cli",
        "@zitadel/config",
        "@playwright/test",
        /^vitest(\/|$)/,
      ],
      // The engine behind the outcome checks is workspace source that is
      // never published: it ships inside this package, as it does in the CLI.
      alwaysBundle: ["@zitadel/login-checks"],
    },
  },
  {
    // CJS build for Playwright's require() path. Its Babel hook transpiles
    // workspace-realpath ESM to CJS while Node still evaluates the .mjs as an
    // ES module, so the require chain must stay CJS end-to-end — which also
    // means bundling the ESM-only workspace deps instead of externalizing.
    entry,
    outDir: "dist",
    format: ["cjs"],
    failOnWarn: true,
    tsconfig: "tsconfig.lib.json",
    dts: false,
    sourcemap: true,
    clean: false,
    target: "es2022",
    deps: {
      neverBundle: ["@zitadel/cli", "@playwright/test"],
      alwaysBundle: [/^@zitadel\/(api|config)(\/|$)/],
    },
  },
]);
