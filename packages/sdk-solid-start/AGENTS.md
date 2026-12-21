# Agent Instructions — `packages/sdk-solid-start`

The SDK rules: [`../AGENTS.md`](../AGENTS.md). The public API standard:
[ADR 090](../../docs/adrs/090-sdk-public-api-standard.md).

## Widgets come from `@zitadel/sdk-solid`

- Keep `src/components.ts` re-exporting the widgets, their types, `businessLocales` and
  `configureZitadel` of `@zitadel/sdk-solid` by name; never `export *`, never drop it as redundant.
- The reasons are in [ADR 090](../../docs/adrs/090-sdk-public-api-standard.md#widgets-come-through-the-framework-sdk); read them before changing it.
- Keep widgets out of `./server` and `./client`: those entries load on edge runtimes.
- Keep `@zitadel/sdk-solid` a runtime `dependency` (not a peer) that builds first.
- Change `src/components.ts` and `public-api.json` with any widget name change in `sdk-solid`;
  `sdk-core`'s contract spec fails on a missing name.
- Keep the `solid` export condition on `./components`: without it Solid's Vite plugin pre-bundles
  the entry and Solid loads twice. `src/__tests__/components.test.ts` checks it.

## Guards in API routes

- **Do not work around the API-route limit.** `ensureAuthenticated` and `ensureUnauthenticated` throw a
  `Response`, which SolidStart honors in a page query and a server function. In a plain API route h3 turns any
  thrown non-`Error` into a `500` by design (h3 issue 1479), so a signed-out visitor gets a `500`, not a `303`.
- **Keep it documented, not patched:** no catch-and-return middleware and no thrown `HTTPError` in the SDK. The
  README and the docs page say to read `getAuth` and return a `Response` in an API route.
