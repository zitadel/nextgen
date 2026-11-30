import nuxtModule from "@mridang/vite-plugin-nuxt-module";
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

export default defineConfig({
  build: {
    sourcemap: true,
    rolldownOptions: {
      output: {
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
    nuxtModule({
      // The plugin bundles src/module.ts itself, and builds src/runtime file by file for
      // the app that installs the module to compile, as Nuxt's own module-builder does.
      entry: Object.fromEntries(
        names
          .filter((name) => {
            return name !== "module";
          })
          .map((name) => {
            return [name, `src/${name}.ts`];
          }),
      ),
      extension,
    }),
  ],
});
