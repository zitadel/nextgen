import { playwright } from "@vitest/browser-playwright";
import { defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

/**
 * `resolve.conditions: ['browser']` makes Vitest resolve the *browser* build of
 * `@lit/react`. Default Node resolution picks `@lit/react`'s SSR build, whose
 * `createComponent` only collects props into a server-render bag and never
 * attaches client event listeners — so the `events` map would not fire under
 * test. The browser build attaches real listeners, matching a real app.
 *
 * `dangerouslyIgnoreUnhandledErrors` is enabled because `@lit/react` binds the
 * `project` property a tick AFTER the custom element upgrades, but
 * `<zitadel-login>` reads its config during its one-shot startup at upgrade
 * time. In a unit test the element therefore starts before the prop is bound
 * and rejects with "requires a config". These are light render/event tests, so
 * that single expected mount-time rejection is ignored. Vitest takes the option only at the root,
 * so it covers the node and edge projects too: an unhandled rejection anywhere in this package
 * will not fail the run, and a spec that needs one caught has to assert it itself.
 */
export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/sdk-react",
    dangerouslyIgnoreUnhandledErrors: true,
    projects: [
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
          include: ["src/**/*.test.{ts,tsx}"],
          exclude: [edgeSpecs, "src/__tests__/**/*.node.test.*", "src/__tests__/**/*.ssr.test.tsx"],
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
          include: ["src/__tests__/**/*.node.test.*", "src/__tests__/**/*.ssr.test.tsx"],
        },
      },
      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.
      edgeProject({ root: import.meta.dirname }),
    ],
  },
});
