import { playwright } from "@vitest/browser-playwright";
import { defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/sdk-vue",
    projects: [
      {
        cacheDir: ".vitest/browser",
        // vue-router reads these two flags of the Vue bundler build, which Vitest does not set.
        define: {
          "process.env": "{}",
          __VUE_OPTIONS_API__: "true",
          __VUE_PROD_DEVTOOLS__: "false",
        },
        test: {
          name: "browser",
          testTimeout: 60_000,
          // A widget loads its template engine and locale on its first render, which on a cold
          // run has taken seconds, so every wait allows 30 s, inside the 60 s per-test budget.
          expect: { poll: { timeout: 30_000 } },
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/**/*.test.{ts,tsx}"],
          exclude: [edgeSpecs, "src/__tests__/**/*.node.test.*", "src/__tests__/**/*.ssr.test.ts"],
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
        test: {
          name: "node",
          globals: true,
          include: ["src/__tests__/**/*.node.test.*", "src/__tests__/**/*.ssr.test.ts"],
        },
      },
      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.
      edgeProject({ root: import.meta.dirname }),
    ],
  },
});
