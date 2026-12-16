import { defineConfig } from "tsdown";

/**
 * One ESM entry with its declarations. Nothing publishes it: the CLI and the
 * test kit bundle this output into their own, declarations included, so
 * `@zitadel/api`, which both of them depend on, stays an import.
 */
export default defineConfig({
  entry: { index: "src/index.ts" },
  outDir: "dist",
  format: ["esm"],
  failOnWarn: true,
  tsconfig: "tsconfig.lib.json",
  dts: true,
  sourcemap: true,
  clean: true,
  target: "es2022",
  deps: { neverBundle: [/^@zitadel\/api(\/|$)/] },
});
