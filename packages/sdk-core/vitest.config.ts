import { playwright } from "@vitest/browser-playwright";
import { apiMockPublicDir } from "@zitadel/api-mock/public-dir";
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
        publicDir: apiMockPublicDir,
        test: {
          name: "browser",
          globals: true,
          include: [
            "src/__tests__/contract-elements.test.ts",
            "src/__tests__/hooks/route-guard.test.ts",
            "src/__tests__/hooks/session-callbacks.test.ts",
            "src/__tests__/hooks/session-store.test.ts",
            "src/__tests__/hooks/user-store.test.ts",
          ],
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
          include: ["src/**/*.test.{ts,tsx}"],
          exclude: [
            edgeSpecs,
            "src/__tests__/contract-elements.test.ts",
            "src/__tests__/hooks/route-guard.test.ts",
            "src/__tests__/hooks/session-callbacks.test.ts",
            "src/__tests__/hooks/session-store.test.ts",
            "src/__tests__/hooks/user-store.test.ts",
          ],
        },
      },
      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.
      edgeProject({ root: import.meta.dirname }),
    ],
  },
});
