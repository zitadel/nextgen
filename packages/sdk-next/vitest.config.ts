import { fileURLToPath } from "node:url";
import { defineConfig, type Plugin } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

// auth.ts imports "server-only", whose default entry throws to keep server
// modules out of client bundles. Tests run outside both module graphs, so
// substitute an empty module (see the stub for details).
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
      if (!/^\s*["']use client["']/.test(code)) {
        return null;
      }
      const names = this.parse(code).body.flatMap((node) => {
        if (node.type === "ExportDefaultDeclaration") {
          return ["default"];
        }
        if (node.type === "ExportAllDeclaration") {
          if (!node.exported) {
            throw new Error('a "use client" module cannot use `export *`: its names are unknown');
          }
          return [node.exported.type === "Identifier" ? node.exported.name : node.exported.value];
        }
        if (node.type !== "ExportNamedDeclaration") {
          return [];
        }
        if (node.declaration?.type === "VariableDeclaration") {
          return node.declaration.declarations.flatMap((declarator) => {
            return declarator.id.type === "Identifier" ? [declarator.id.name] : [];
          });
        }
        if (
          (node.declaration?.type === "FunctionDeclaration" ||
            node.declaration?.type === "ClassDeclaration") &&
          node.declaration.id
        ) {
          return [node.declaration.id.name];
        }
        return node.specifiers.map((specifier) => {
          return specifier.exported.type === "Identifier"
            ? specifier.exported.name
            : specifier.exported.value;
        });
      });
      return names
        .map((name, index) => {
          return [
            `function reference${index}() { throw new Error(${JSON.stringify(`${name} is a client reference and cannot be called on the server`)}); }`,
            `export { reference${index} as ${JSON.stringify(name)} };`,
          ].join("\n");
        })
        .join("\n");
    },
  };
}

export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: "@zitadel/sdk-next",
    projects: [
      {
        cacheDir: ".vitest/jsdom",
        // The browser build of @lit/react binds element properties; its Node
        // build only collects them for server rendering.
        resolve: { alias, conditions: ["browser"] },
        test: {
          name: "jsdom",
          globals: true,
          environment: "jsdom",
          include: ["src/**/*.{test,spec}.{ts,tsx}"],
          exclude: [edgeSpecs],
        },
      },
      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.
      edgeProject({
        root: import.meta.dirname,
        // Next's edge bundler adds both.
        conditions: ["react-server", "edge-light"],
        plugins: [clientReferences()],
      }),
    ],
  },
});
