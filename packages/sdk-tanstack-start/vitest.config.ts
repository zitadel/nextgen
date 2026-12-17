import { playwright } from "@vitest/browser-playwright";
import { defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

const SIGN_OUT_SPEC = "src/__tests__/sign-out.test.ts";

/**
 * Two projects in one config:
 *
 * - `node`: the request middleware and the rest of the server code.
 * - `browser` (Chromium): the `/components` widgets, server-rendered and then hydrated.
 *   `resolve.conditions: ['browser']` resolves the browser build of
 *   `@lit/react`, which binds props and listeners on the client the way a real
 *   app's bundle does; its default Node build only renders.
 */
export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/sdk-tanstack-start",
    projects: [
      {
        cacheDir: ".vitest/node",
        test: {
          name: "node",
          globals: true,
          environment: "node",
          include: ["src/**/*.test.{ts,tsx}"],
          exclude: ["src/**/components.test.tsx", SIGN_OUT_SPEC, edgeSpecs],
        },
      },
      {
        cacheDir: ".vitest/browser",
        resolve: { conditions: ["browser"] },
        test: {
          name: "browser",
          testTimeout: 60_000,
          // A widget loads its template engine and locale on its first render, which on a cold
          // run has taken seconds, so every wait allows 30 s, inside the 60 s per-test budget.
          expect: { poll: { timeout: 30_000 } },
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/**/components.test.tsx", SIGN_OUT_SPEC],
          browser: {
            enabled: true,
            provider: playwright(),
            headless: true,
            instances: [{ browser: "chromium" }],
          },
        },
      },
      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.
      edgeProject({ root: import.meta.dirname }),
    ],
  },
});
