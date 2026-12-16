import { defineConfig } from "vitest/config";

import { baseTest } from "@zitadel/vitest-config";

export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/login-checks",
    environment: "node",
    include: ["tests/unit/**/*.test.ts"],
  },
});
