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
        define: { "process.env": "{}" },
        test: {
          name: "browser",
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/**/*.{test,spec}.{ts,tsx}"],
          exclude: [edgeSpecs, "src/index.spec.ts", "src/**/*.ssr.spec.ts"],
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
          include: ["src/index.spec.ts", "src/**/*.ssr.spec.ts"],
        },
      },
      edgeProject({ root: import.meta.dirname }),
    ],
  },
});
