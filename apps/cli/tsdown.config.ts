import { defineConfig } from "tsdown";

/**
 * Single-entry build for oclif's explicit command strategy: `src/index.ts`
 * exports the `COMMANDS` table (hand-written commands plus the ones built
 * from the resource registry) and oclif loads `dist/index.mjs` at runtime.
 * The root help class is built alongside it for `oclif.helpClass`, and the
 * unknown-command and `--version` hooks for `oclif.hooks`.
 * `@oclif/*` (core + plugins) stays external — resolved from node_modules at
 * runtime, never bundled — which is what lets the plugin system work.
 */
export default defineConfig({
  entry: {
    index: "src/index.ts",
    "cli/help": "src/cli/help.ts",
    "hooks/command-not-found": "src/cli/hooks/command-not-found.ts",
    "hooks/version-notice": "src/cli/hooks/version-notice.ts",
    "hooks/json-shortcuts": "src/cli/hooks/json-shortcuts.ts",
    "hooks/integrity-mode": "src/cli/hooks/integrity-mode.ts",
  },
  outDir: "dist",
  tsconfig: "tsconfig.app.json",
  format: ["esm"],
  failOnWarn: true,
  dts: false,
  sourcemap: true,
  clean: true,
  shims: true,
  deps: { neverBundle: [/^@oclif\//] },
  target: false,
});
