import { defineConfig } from "tsdown";

/** The `zitadel` binary: one file, with the workspace packages it reads bundled in. */
export default defineConfig({
  entry: { bin: "src/bin.ts" },
  outDir: "dist",
  format: ["esm"],
  failOnWarn: true,
  tsconfig: "tsconfig.lib.json",
  sourcemap: true,
  clean: true,
  target: "es2022",
  platform: "node",
});
