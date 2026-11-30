import { playwright } from "@vitest/browser-playwright";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { configDefaults, defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

import { loadServerLogin, renderServerLogin } from "./src/server-markup.node";

/**
 * Two projects in one config:
 *
 * - `browser` (Chromium): the components compiled for the browser, mounted and
 *   hydrated with Svelte's browser build.
 * - `node`: `*.ssr.test.ts` renders the components with `svelte/server`,
 *   which the plugin compiles for the server, without the `browser` condition.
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
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/**/*.test.ts"],
          exclude: [
            ...configDefaults.exclude,
            ".svelte-kit/**",
            "src/__tests__/**/*.ssr.test.ts",
            "src/__tests__/package-manifest.node.test.ts",
            "src/__tests__/lib/attributes.ssr.test.ts",
            edgeSpecs,
          ],
          browser: {
            enabled: true,
            provider: playwright(),
            headless: true,
            instances: [{ browser: "chromium" }],
            commands: {
              loadServerLogin: () => loadServerLogin(),
              renderServerLogin: (_context, props) => renderServerLogin(props),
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
          include: [
            "src/__tests__/**/*.ssr.test.ts",
            "src/__tests__/package-manifest.node.test.ts",
          ],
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
