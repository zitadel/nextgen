import { playwright } from "@vitest/browser-playwright";
import solid from "vite-plugin-solid";
import { defineConfig } from "vitest/config";

import { renderServerLogin } from "./src/server-markup.node";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

/**
 * Three projects in one config, one per way Solid compiles the wrappers:
 *
 * - `browser` (Chromium): compiled for the browser, as a client-only Solid app runs
 *   them.
 * - `ssr` (node): `*.ssr.spec.tsx` is compiled for the server with
 *   `vite-plugin-solid({ ssr: true })`, as a server-rendering app runs them.
 * - `hydrate` (Chromium): `*.hydrate.spec.tsx` is compiled for hydration
 *   (`hydratable`) and takes its server markup from the server compile of the
 *   same wrappers, which runs in Node (`renderServerLogin`).
 */
export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    globalSetup: ["@zitadel/vitest-config/server-build"],
    name: "@zitadel/sdk-solid",
    projects: [
      {
        cacheDir: ".vitest/browser",
        plugins: [solid()],
        test: {
          name: "browser",
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/**/*.{test,spec}.{ts,tsx}"],
          exclude: [
            "src/**/*.ssr.spec.tsx",
            "src/**/*.hydrate.spec.tsx",
            "src/package-manifest.node.spec.ts",
            edgeSpecs,
          ],
          browser: {
            enabled: true,
            provider: playwright(),
            headless: true,
            instances: [{ browser: "chromium" }],
          },
        },
      },
      {
        cacheDir: ".vitest/ssr",
        plugins: [solid({ ssr: true })],
        test: {
          name: "ssr",
          globals: true,
          environment: "node",
          include: ["src/**/*.ssr.spec.tsx", "src/package-manifest.node.spec.ts"],
        },
      },
      {
        cacheDir: ".vitest/hydrate",
        plugins: [solid({ solid: { hydratable: true } })],
        test: {
          name: "hydrate",
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/**/*.hydrate.spec.tsx"],
          browser: {
            enabled: true,
            provider: playwright(),
            headless: true,
            instances: [{ browser: "chromium" }],
            commands: { renderServerLogin: (_context, props) => renderServerLogin(props) },
          },
        },
      },
      edgeProject({
        root: import.meta.dirname,
        conditions: ["worker"],
        plugins: [solid({ ssr: true })],
      }),
    ],
  },
});
