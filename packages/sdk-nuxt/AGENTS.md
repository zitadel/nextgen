# Agent Instructions — `packages/sdk-nuxt`

The SDK rules: [`../AGENTS.md`](../AGENTS.md). The public API standard:
[ADR 090](../../docs/adrs/090-sdk-public-api-standard.md).

## Widgets come from `@zitadel/sdk-vue`

- Keep `src/components.ts` re-exporting the widgets, their types, `businessLocales` and
  `configureZitadel` of `@zitadel/sdk-vue` by name; never `export *`, never drop it as redundant.
- The reasons are in [ADR 090](../../docs/adrs/090-sdk-public-api-standard.md#widgets-come-through-the-framework-sdk); read them before changing it.
- Keep widgets out of `./server` and `./client`: those entries load on edge runtimes.
- Keep `@zitadel/sdk-vue` a runtime `dependency` (not a peer) that builds first.
- Change `src/components.ts` and `public-api.json` with any widget name change in `sdk-vue`;
  `sdk-core`'s contract spec fails on a missing name.

## The old `nextgen` names are refused

- Keep `refuseLegacyConfig` (`src/runtime/lib/legacy.ts`) throwing for the `nextgen` config key,
  `runtimeConfig.nextgen`, `NUXT_NEXTGEN_*` and `NUXT_PUBLIC_NEXTGEN_*` variables, and
  `runtimeConfig.public.nextgenProxyPath` and `nextgenApiBase`.
- Call it from the module (the build's environment) and from `runtime/server/handler.ts`
  (the running server's environment); a variable set only on the server needs the second.
- Nuxt ignores a key no module reads, so a kept `nextgen: { protectedRoutes }` would
  leave pages open; `src/__tests__/lib/legacy.test.ts` pins each name.

## The build

- Build with Vite and `@mridang/vite-plugin-nuxt-module` (`vite.config.ts`): it bundles
  `src/module.ts` and ships `src/runtime` file by file for the app to compile, as
  `@nuxt/module-builder` 2 does.
- List a new entry in `vite.config.ts` and `knip.config.js`; Knip cannot read the plugin's entries.
- Keep module code (`src/*.ts` and what it imports by value) loadable by Node: relative imports
  carry `.ts`.
- `tsconfig.json` references the parts that `dev:prepare` (`nuxt-module-prepare`) generates in
  `.nuxt`; a task that loads it depends on `dev:prepare`. Never add a `declare module "#imports"`
  stub: it would replace Nuxt's.
- The specs' `#imports` is the app's; type a Nitro-only name that a spec loads in the
  augmentation `src/__tests__/stubs/nitro-imports.d.ts`.
