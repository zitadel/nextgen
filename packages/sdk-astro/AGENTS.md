# Agent Instructions — `packages/sdk-astro`

The SDK rules: [`../AGENTS.md`](../AGENTS.md). The public API standard:
[ADR 090](../../docs/adrs/090-sdk-public-api-standard.md).

## No UI SDK, no hooks

- Astro has no component lifecycle, so this SDK exports no `use*` hook and no widget wrapper;
  `./components` is declared `other` in `public-api.json` for that reason.
- Keep `src/components.ts` importing `@zitadel/components` (it registers the `<zitadel-*>` elements) and
  re-exporting `sessionStore`, `userStore`, `signIn`, `signOut`, `onSignedIn`, `onSignedOut` and the widget types by name; never `export *`.
- Keep widgets out of `./server` and `./client`: those entries load on edge runtimes.
- Keep `@zitadel/components` a runtime `dependency` (not a peer) that builds first.

## The middleware

- Keep `src/middleware.ts` a port of the other server SDKs' handlers; shared logic lives in `sdk-core/src/middleware.ts`.
- Write session cookies as `set-cookie` headers on the response; never through `context.cookies`, whose
  encoding and `Secure` defaults differ from the contract's.
- Pass a prerendered page straight to `next` before reading any header or cookie.
- The proxy answers from the 404 fallback route that Astro renders for an unmatched URL. A
  prerendered `404.astro` removes that route, so docs and fixtures must never prerender it.
