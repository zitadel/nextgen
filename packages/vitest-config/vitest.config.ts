import { defineConfig } from "vitest/config";

import { baseTest } from "@zitadel/vitest-config";

export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/vitest-config",
    environment: "node",
    // This package's sources are the .mjs files, which the shared include leaves out.
    coverage: { ...baseTest.coverage, include: ["src/**/*.mjs"] },
  },
});
