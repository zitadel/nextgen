import nuxtModule from "@mridang/vite-plugin-nuxt-module";
import { defineConfig } from "vite";

import pkg from "./package.json" with { type: "json" };

// Every `exports` entry but `./module` is a bundled entry. The plugin bundles
// src/module.ts itself and builds src/runtime file by file, which the app that
// installs the module compiles, as Nuxt's own module-builder does.
const names = Object.values(pkg.exports)
  .map((target) => {
    return target.import.replace(/^\.\/dist\/|\.js$/g, "");
  })
  .filter((name) => {
    return name !== "module";
  });

export default defineConfig({
  plugins: [
    nuxtModule({
      entry: Object.fromEntries(
        names.map((name) => {
          return [name, `src/${name}.ts`];
        }),
      ),
      // The package is `"type": "module"`, so its files end in `.js`, not `.mjs`.
      extension: ".js",
    }),
  ],
});
