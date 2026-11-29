import { playwright } from "@vitest/browser-playwright";
import { defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/sdk-core",
    projects: [
      {
        cacheDir: ".vitest/browser",
        test: {
          name: "browser",
          globals: true,
          include: ["src/contract-elements.spec.ts"],
          exclude: [edgeSpecs],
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
          environment: "node",
          include: ["src/**/*.{test,spec}.{ts,tsx}"],
          exclude: [edgeSpecs, "src/contract-elements.spec.ts"],
        },
      },
      edgeProject({ root: import.meta.dirname }),
    ],
  },
});
