import { playwright } from "@vitest/browser-playwright";
import { defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

import { renderBindHarness, renderServerLogin } from "./src/__tests__/server-markup.node";

/** The spec that mounts the widgets this SDK re-exports, which needs a real browser. */
const WIDGET_SPEC = "src/__tests__/components.test.ts";

/**
 * The hook specs mount Remix components in the browser, where the stores and the mock API run. A
 * `.ssr.test.tsx` spec renders a component on the server instead, so the browser project skips it.
 */
const HOOK_SPECS = "src/__tests__/hooks/*.test.tsx";
const HOOK_SSR_SPECS = "src/__tests__/hooks/*.ssr.test.tsx";

/** The widget component specs: one mounts in the browser, one renders on the server. */
const COMPONENT_SPEC = "src/__tests__/widgets.test.tsx";
const COMPONENT_SSR_SPEC = "src/__tests__/widgets.ssr.test.tsx";
const HYDRATE_SPEC = "src/__tests__/widgets.hydrate.test.tsx";

export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    globalSetup: ["@zitadel/vitest-config/server-build"],
    name: "@zitadel/sdk-remix",
    projects: [
      {
        cacheDir: ".vitest/node",
        test: {
          name: "node",
          globals: true,
          environment: "node",
          include: ["src/**/*.test.ts", HOOK_SSR_SPECS, COMPONENT_SSR_SPEC],
          exclude: [edgeSpecs, WIDGET_SPEC, COMPONENT_SPEC, HYDRATE_SPEC],
        },
      },
      {
        cacheDir: ".vitest/browser",
        resolve: { conditions: ["browser"] },
        test: {
          name: "browser",
          testTimeout: 60_000,
          // A component's first render loads the mock API and the widget on a cold run, so every
          // wait allows 30 s, inside the 60 s per-test budget.
          expect: { poll: { timeout: 30_000 } },
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: [WIDGET_SPEC, COMPONENT_SPEC, HYDRATE_SPEC, HOOK_SPECS],
          exclude: [HOOK_SSR_SPECS],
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
      edgeProject({ root: import.meta.dirname }),
    ],
  },
});
