import { playwright } from "@vitest/browser-playwright";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { configDefaults, defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

import { renderServerLogin } from "./src/server-markup.node";

/**
 * Two projects in one config:
 *
 * - `browser` (Chromium): the components compiled for the browser, mounted and
 *   hydrated with Svelte's browser build.
 * - `ssr` (node): `*.ssr.spec.ts` renders the components with `svelte/server`,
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
          include: ["src/**/*.{test,spec}.ts"],
          exclude: [
            ...configDefaults.exclude,
            ".svelte-kit/**",
            "src/**/*.ssr.spec.ts",
            "src/package-manifest.node.spec.ts",
            "src/lib/attributes.ssr.spec.ts",
            edgeSpecs,
          ],
          browser: {
            enabled: true,
            provider: playwright(),
            headless: true,
            instances: [{ browser: "chromium" }],
            commands: { renderServerLogin: (_context, props) => renderServerLogin(props) },
          },
        },
      },
      {
        cacheDir: ".vitest/ssr",
        plugins: [svelte()],
        test: {
          name: "ssr",
          globals: true,
          environment: "node",
          include: ["src/**/*.ssr.spec.ts", "src/package-manifest.node.spec.ts"],
          exclude: [...configDefaults.exclude, ".svelte-kit/**"],
        },
      },
      edgeProject({
        root: import.meta.dirname,
        polyfilledPackages: ["svelte"],
        plugins: [svelte()],
      }),
    ],
  },
});
