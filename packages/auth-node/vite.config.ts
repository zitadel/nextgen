import dts from "unplugin-dts/vite";
import { defineConfig } from "vite";

import pkg from "./package.json" with { type: "json" };

// Every `exports` entry with an `import` target is a build entry; a types-only entry
// (sdk-next's `./jsx`) has none and is copied by the declaration pass instead.
const targets = Object.values(pkg.exports).flatMap((target) => {
  return "import" in target ? [target.import] : [];
});
const names = targets.map((target) => {
  return target.replace(/^\.\/dist\/|\.m?js$/g, "");
});
const esmOnly = targets.every((target) => {
  return target.endsWith(".mjs");
});
const extension = esmOnly ? ".mjs" : ".js";
const manifest: {
  dependencies?: Record<string, string>;
  peerDependencies?: Record<string, string>;
} = pkg;
const dependencies = Object.keys({
  ...manifest.dependencies,
  ...manifest.peerDependencies,
});

export default defineConfig({
  build: {
    sourcemap: true,
    target: "node24",
    lib: {
      entry: Object.fromEntries(
        names.map((name) => {
          // No extension, so Vite resolves `.ts` and `.tsx` entries alike.
          return [name, `src/${name}`];
        }),
      ),
      formats: ["es"],
    },
    rolldownOptions: {
      external: (id) => {
        // Only `src/node` and `src/telemetry` import from `node:`.
        return (
          id.startsWith("node:") ||
          dependencies.some((name) => {
            return id === name || id.startsWith(`${name}/`);
          })
        );
      },
      onwarn: (warning, warn) => {
        // Rolldown reports every "use client" directive, even the ones
        // preserveModules keeps at the top of their own file.
        if (warning.code !== "PLUGIN_TIMINGS" && warning.code !== "MODULE_LEVEL_DIRECTIVE") {
          throw new Error(warning.message);
        }
        warn(warning);
      },
      output: {
        // One output file per source file, under the same path as in src, so each
        // "use client" module keeps its directive, as React server components need.
        preserveModules: true,
        preserveModulesRoot: "src",
        entryFileNames: `[name]${extension}`,
        chunkFileNames: `[name]-[hash]${extension}`,
        minify: {
          compress: {
            keepNames: {
              function: true,
              class: true,
            },
          },
          mangle: {
            keepNames: true,
          },
          codegen: {
            removeWhitespace: true,
          },
        },
      },
    },
  },
  plugins: [
    dts({
      tsconfigPath: "./tsconfig.lib.json",
      // Copies hand-written declarations such as sdk-next's src/jsx.d.ts.
      copyDtsFiles: true,
      afterDiagnostic: (diagnostics) => {
        if (diagnostics.length > 0) {
          throw new Error("the declarations have type errors");
        }
      },
      outDirs: {
        dir: "dist",
        moduleFormat: extension === ".mjs" ? "esm" : undefined,
      },
    }),
  ],
});
