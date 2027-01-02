import { baseTest, edgeProject } from "@zitadel/vitest-config";
import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    ...baseTest,
    name: "@zitadel/auth",
    projects: [
      {
        test: {
          name: "node",
          globals: true,
          environment: "node",
          include: ["test/**/*.test.ts"],
          typecheck: {
            enabled: true,
            include: ["test/**/*.test-d.ts"],
            tsconfig: "./tsconfig.spec.json",
          },
        },
      },
      // The core must also run where Node built-ins do not exist.
      edgeProject({
        root: import.meta.dirname,
        include: ["test/**/*.test.ts"],
        // These parts need Node itself.
        exclude: ["test/index.test.ts", "test/node/**", "test/fastify/**", "test/telemetry/**"],
      }),
    ],
  },
});
