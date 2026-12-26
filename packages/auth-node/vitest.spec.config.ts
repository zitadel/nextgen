import { baseTest } from "@zitadel/vitest-config";
import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    ...baseTest,
    name: "@zitadel/auth-spec",
    environment: "node",
    include: ["spec/**/*.spec.ts"],
    globalSetup: ["spec/server.ts"],
    testTimeout: 60_000,
    hookTimeout: 300_000,
    coverage: { enabled: false },
  },
});
