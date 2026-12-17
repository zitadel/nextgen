import { fileURLToPath } from "node:url";
import { playwright } from "@vitest/browser-playwright";
import { defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

// Stub Nuxt's `#imports` virtual module so vitest can resolve sources that
// pull from it (e.g. `useRuntimeConfig`) without bootstrapping Nuxt's module
// resolver.
const alias = {
  "#imports": fileURLToPath(new URL("./src/__tests__/stubs/nuxt-imports.ts", import.meta.url)),
};

/** The spec that mounts the widgets this SDK re-exports, which needs a real browser. */
const SIGN_OUT_SPEC = "src/__tests__/sign-out.test.ts";
const WIDGET_SPEC = "src/__tests__/components.test.ts";

export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/sdk-nuxt",
    projects: [
      {
        cacheDir: ".vitest/node",
        resolve: { alias },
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
        resolve: { conditions: ["browser"] },
        define: { "process.env": "{}" },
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
      edgeProject({
        root: import.meta.dirname,
        alias,
        // h3 depends on `node-mock-http` for its Node adapter, which Nitro's edge
        // presets polyfill with unenv; nothing of ours reaches a Node built-in.
        polyfilledPackages: ["node-mock-http"],
      }),
    ],
  },
});
