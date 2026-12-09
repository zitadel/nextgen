import { resolve } from "node:path";

import { defineConfig } from "vitest/config";

import { baseTest } from "@zitadel/vitest-config";

export default defineConfig({
  cacheDir: ".vitest",
  resolve: { alias: { "@": resolve(import.meta.dirname, "src") } },
  test: {
    ...baseTest,
    name: "@zitadel/demo-shop",
    environment: "node",
    coverage: { ...baseTest.coverage, include: ["src/lib/**/*.ts"] },
  },
});
