import { playwright } from "@vitest/browser-playwright";
import { fileURLToPath } from "node:url";
import { defineConfig, type Plugin } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

const alias = {
  "server-only": fileURLToPath(new URL("./src/__tests__/stubs/server-only.ts", import.meta.url)),
};

/**
 * Next compiles a `"use client"` module, in the server graph the edge entries
 * run in, into references that throw when called there, and runs the real module
 * only in the client graph. Vitest has one graph, where the real module would
 * run against the server build of React, which has no `createContext`. This
 * does what Next does: it swaps each such module for its throwing references.
 */
function clientReferences(): Plugin {
  return {
    name: "client-references",
    enforce: "post",
    transform(code) {
      if (!/^\s*["']use client["']/.test(code)) return null;
      const names = this.parse(code).body.flatMap((node) => {
        if (node.type !== "ExportNamedDeclaration") {
          return [];
        }
        if (node.declaration?.type === "FunctionDeclaration" && node.declaration.id) {
          return [node.declaration.id.name];
        }
        return node.specifiers.map((specifier) => {
          return specifier.exported.type === "Identifier"
            ? specifier.exported.name
            : specifier.exported.value;
        });
      });
      return names
        .map(
          (name) =>
            `export function ${name}() { throw new Error("${name} is a client reference and cannot be called on the server"); }`,
        )
        .join("\n");
    },
  };
}

/** The specs that mount components in a real DOM; every other spec runs in Node. */
const domSpecs = ["src/__tests__/components.test.tsx", "src/__tests__/useAuth.test.tsx"];

export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/sdk-next",
    projects: [
      {
        cacheDir: ".vitest/browser",
        resolve: { alias, conditions: ["browser"] },
        test: {
          name: "browser",
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: [...domSpecs],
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
        resolve: { alias, conditions: ["browser"] },
        test: {
          name: "node",
          globals: true,
          // The first middleware case loads the whole handler cold, which can
          // outrun the default per-test budget on a busy runner.
          testTimeout: 60_000,
          include: ["src/**/*.test.{ts,tsx}"],
          exclude: [edgeSpecs, ...domSpecs],
        },
      },
      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.
      edgeProject({
        root: import.meta.dirname,
        conditions: ["react-server", "edge-light"],
        plugins: [clientReferences()],
      }),
    ],
  },
});
