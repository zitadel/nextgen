import { playwright } from "@vitest/browser-playwright";
import solid from "vite-plugin-solid";
import { defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

/** The spec that mounts the widgets this SDK re-exports, which needs a real browser. */
const SIGN_OUT_SPEC = "src/__tests__/sign-out.test.ts";
const WIDGET_SPEC = "src/__tests__/components.test.tsx";

export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/sdk-solid-start",
    projects: [
      {
        cacheDir: ".vitest/node",
        test: {
          name: "node",
          globals: true,
          environment: "node",
          include: ["src/**/*.test.{ts,tsx}"],
          exclude: [edgeSpecs, WIDGET_SPEC, SIGN_OUT_SPEC],
        },
      },
      {
        cacheDir: ".vitest/browser",
        plugins: [solid()],
        resolve: { conditions: ["browser"] },
        test: {
          name: "browser",
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: [WIDGET_SPEC, SIGN_OUT_SPEC],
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
