import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

import pkg from "./package.json" with { type: "json" };
import { clientReferences } from "./src/__tests__/client-references.js";

export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    name: pkg.name,
    projects: [
      {
        cacheDir: ".vitest/jsdom",
        resolve: {
          // auth.ts imports "server-only", whose default entry throws to keep server
          // modules out of client bundles. Tests run outside both module graphs, so
          // substitute an empty module (see the stub for details).
          alias: {
            "server-only": fileURLToPath(
              new URL("./src/__tests__/stubs/server-only.ts", import.meta.url),
            ),
          },
          // The browser build of @lit/react binds element properties; its Node
          // build only collects them for server rendering.
          conditions: ["browser"],
        },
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
        // Next swaps each "use client" module for references in the server graph.
        plugins: [clientReferences()],
      }),
    ],
  },
});
