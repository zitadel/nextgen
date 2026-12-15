import { playwright } from "@vitest/browser-playwright";
import solid from "vite-plugin-solid";
import { defineConfig } from "vitest/config";

import { renderBindHarness, renderServerLogin } from "./src/__tests__/server-markup.node";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

/**
 * Three projects in one config, one per way Solid compiles the wrappers:
 *
 * - `browser` (Chromium): compiled for the browser, as a client-only Solid app runs
 *   them.
 * - `node`: `*.ssr.test.tsx` is compiled for the server with
 *   `vite-plugin-solid({ ssr: true })`, as a server-rendering app runs them.
 * - `hydrate` (Chromium): `*.hydrate.test.tsx` is compiled for hydration
 *   (`hydratable`) and takes its server markup from the server compile of the
 *   same wrappers, which runs in Node (`renderServerLogin`).
 *
 * The project that renders through a framework's server build boots it on first use, which
 * outruns the default per-test budget on a cold machine, so that project raises `testTimeout`.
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
          testTimeout: 60_000,
          // A widget loads its template engine and locale on its first render, which on a cold
          // run has taken seconds, so every wait allows 30 s, inside the 60 s per-test budget.
          expect: { poll: { timeout: 30_000 } },
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/**/*.test.{ts,tsx}"],
          exclude: [
            "src/__tests__/**/*.ssr.test.tsx",
            "src/__tests__/**/*.hydrate.test.tsx",
            "src/__tests__/**/*.node.test.*",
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
        cacheDir: ".vitest/node",
        plugins: [solid({ ssr: true })],
        test: {
          name: "node",
          globals: true,
          environment: "node",
          include: ["src/__tests__/**/*.ssr.test.tsx", "src/__tests__/**/*.node.test.*"],
        },
      },
      {
        cacheDir: ".vitest/hydrate",
        plugins: [solid({ solid: { hydratable: true } })],
        test: {
          name: "hydrate",
          testTimeout: 60_000,
          // A widget loads its template engine and locale on its first render, which on a cold
          // run has taken seconds, so every wait allows 30 s, inside the 60 s per-test budget.
          expect: { poll: { timeout: 30_000 } },
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/__tests__/**/*.hydrate.test.tsx"],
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
      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.
      edgeProject({
        root: import.meta.dirname,
        conditions: ["worker"],
        plugins: [solid({ ssr: true })],
      }),
    ],
  },
});
