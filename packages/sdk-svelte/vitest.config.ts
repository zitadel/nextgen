import { playwright } from "@vitest/browser-playwright";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { configDefaults, defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

import { renderBindHarness, renderServerLogin } from "./src/__tests__/server-markup.node";

/**
 * Two projects in one config:
 *
 * - `browser` (Chromium): the components compiled for the browser, mounted and
 *   hydrated with Svelte's browser build.
 * - `node`: `*.ssr.test.ts` renders the components with `svelte/server`,
 *   which the plugin compiles for the server, without the `browser` condition.
 *
 * The project that renders through a framework's server build boots it on first use, which
 * outruns the default per-test budget on a cold machine, so that project raises `testTimeout`.
 */
export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/sdk-svelte",
    globalSetup: ["@zitadel/vitest-config/server-build"],
    projects: [
      {
        cacheDir: ".vitest/browser",
        plugins: [svelte()],
        resolve: {
          conditions: ["browser"],
        },
        test: {
          name: "browser",
          testTimeout: 60_000,
          // A widget loads its template engine and locale on its first render, which on a cold
          // run has taken seconds, so every wait allows 30 s, inside the 60 s per-test budget.
          expect: { poll: { timeout: 30_000 } },
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/**/*.test.ts"],
          exclude: [
            ...configDefaults.exclude,
            ".svelte-kit/**",
            "src/__tests__/**/*.ssr.test.ts",
            "src/__tests__/**/*.node.test.*",
            edgeSpecs,
          ],
          browser: {
            enabled: true,
            provider: playwright(),
            headless: true,
            instances: [{ browser: "chromium" }],
            commands: {
              renderServerLogin: (_context, props) => renderServerLogin(props),
              renderBindHarness: () => renderBindHarness(),
            },
          },
        },
      },
      {
        cacheDir: ".vitest/node",
        plugins: [svelte()],
        test: {
          name: "node",
          globals: true,
          environment: "node",
          include: ["src/__tests__/**/*.ssr.test.ts", "src/__tests__/**/*.node.test.*"],
          exclude: [...configDefaults.exclude, ".svelte-kit/**"],
        },
      },
      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.
      edgeProject({
        root: import.meta.dirname,
        polyfilledPackages: ["svelte"],
        plugins: [svelte()],
      }),
    ],
  },
});
