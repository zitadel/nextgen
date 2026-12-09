import { builder } from "@nuxt/module-builder/tsdown";
import { defineConfig } from "tsdown";

// `src/module.ts` is bundled and `src/runtime/` is transpiled file by file; these are the package's
// other entries.
export default defineConfig({
  plugins: [
    builder({
      entries: ["./src/index", "./src/server", "./src/client", "./src/components"],
    }),
  ],
});
