# Agent Instructions — `packages/sdk-remix`

The SDK rules: [`../AGENTS.md`](../AGENTS.md). The public API standard:
[ADR 090](../../docs/adrs/090-sdk-public-api-standard.md).

## No UI SDK, and hooks take the handle

- This SDK has no separate UI SDK. Its hooks take the component handle as their first argument, such
  as `useSession(handle)`, and keep the names the other UI SDKs use.
- The widget components live in `src/widgets.tsx`; keep their names and props equal to the other UI SDKs'.
- Keep `src/components.ts` importing `@zitadel/components` (it registers the `<zitadel-*>` elements) and
  re-exporting the widgets, hooks, stores, actions and types by name; never `export *`.
- Keep widgets out of `./server` and `./client`: those entries load on edge runtimes.
- Keep `@zitadel/components` a runtime `dependency` (not a peer) that builds first.

## The middleware

- Keep `src/middleware.ts` a port of the other server SDKs' handlers; shared logic lives in `sdk-core/src/middleware.ts`.
- Write session cookies as `set-cookie` headers on the response; never through a framework cookie helper,
  whose encoding and `Secure` defaults differ from the contract's.
- The proxy answers from the router's own `/__nextgen/*` path. The app must list the SDK in its asset
  server's `allowPackages` and define `process.env.NODE_ENV` for the browser code, as the conformance fixture does.
