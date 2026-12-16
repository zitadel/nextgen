import { defineConfig } from "tsdown";

/**
 * Library build for `@zitadel/api`.
 *
 * The orval-generated client is consumed two ways:
 *
 * - Workspace dev — Vite/Vitest with `resolve.conditions` set to
 *   `@zitadel/source` resolves the `exports` map straight to
 *   `src/**\/*.ts`, so iteration is hot and no rebuild is needed.
 * - External production builds (e.g. `nuxt build` consuming the
 *   built `@zitadel/components` dist) get the default
 *   `import` condition and load these `.mjs` files instead.
 *
 * Each subpath the components package imports gets its own entry so
 * Rollup can resolve `@zitadel/api/runtime/base-url`,
 * `@zitadel/api/generated/endpoints/zitadelNextGen`, etc.
 * directly.
 */
export default defineConfig({
  entry: {
    "runtime/base-url": "src/runtime/base-url.ts",
    "runtime/client": "src/runtime/client.ts",
    "runtime/fetch": "src/runtime/fetch.ts",
    "runtime/paging": "src/runtime/paging.ts",
    "runtime/api-factory": "src/runtime/api-factory.ts",
    "runtime/config": "src/runtime/config.ts",
    "runtime/emit": "src/runtime/emit.ts",
    "runtime/return-path": "src/runtime/return-path.ts",
    "runtime/session-broadcast": "src/runtime/session-broadcast.ts",
    "runtime/session-end": "src/runtime/session-end.ts",
    "generated/model/index": "src/generated/model/index.ts",
    "generated/endpoints/zitadelNextGen": "src/generated/endpoints/zitadelNextGen.ts",
    "generated/endpoints/zitadelNextGen.msw": "src/generated/endpoints/zitadelNextGen.msw.ts",
    "generated/endpoints/zitadelNextGen.zod": "src/generated/endpoints/zitadelNextGen.zod.ts",
    "generated/operations": "src/generated/operations.ts",
    "generated/errors": "src/generated/errors.ts",
  },
  outDir: "dist",
  format: ["esm"],
  failOnWarn: true,
  tsconfig: "tsconfig.lib.json",
  dts: true,
  sourcemap: true,
  clean: true,
  target: "es2022",
  deps: { neverBundle: ["msw", "zod", "@faker-js/faker"] },
});
