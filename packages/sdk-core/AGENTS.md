# Agent Instructions — `packages/sdk-core`

The SDK rules: [`../AGENTS.md`](../AGENTS.md). The public API standard:
[ADR 090](../../docs/adrs/090-sdk-public-api-standard.md).

## The seam to the API package

`sdk-core` is the only SDK that touches `@zitadel/api`. An SDK reads the
project configuration from `@zitadel/sdk-core/config`.

- **Import `@zitadel/api` only in `sdk-core`.** The generated client changes
  with the OpenAPI document; an SDK must not change with it.
- **Declare a name an app can see by hand,** never re-export a generated type
  (`ZitadelFlowStep`, or `ZitadelProject` in `config.ts`).
- **Add a check next to every hand-written type** that the generated type still
  fits it (`types.spec.ts`, `config.spec.ts`), and keep the field set small.
- **Keep a field out of `ZitadelFlowStep` unless an app needs it.** A
  first-party app that needs more names the generated type itself.
- **Mark a helper that only SDKs use `@internal`** (`widgetTags`,
  `standardAttributes`, the `*EventMap` types); no SDK re-exports it.
- **Link from a re-exported type only to names every SDK exports,** and write
  a default with `@defaultValue` on every `ZitadelMiddlewareOptions` property.
- **Do not add a handler name here.** Each meta-framework SDK names its own
  server entry after its framework; see the SDK rules.

## Growing the public types

- **Handle a closed union the server may grow with a default branch:**
  `ZitadelFlowPurpose`, `ZitadelFlowBehavior`, `ZitadelSessionStatus` and
  `ZitadelSessionErrorCode`; say so in the TSDoc of each.
- **Add a new field to an options or state interface as optional,** so no
  existing caller breaks; an output type only gains fields.
- **Put a new connection setting on `ZitadelProject` and `ZitadelConfig`,**
  never as a new flat shortcut option on an SDK.

## Adding a resource

A resource is a shared browser read with a store, like `sessionStore`.

- **Put the store in `src/hooks/<name>-store.ts`,** built with `createKeyedResource` and
  `createResourceStore` from `src/hooks/resource-store.ts`; never key or time a store by hand.
- **Export the store and its types from `src/session.ts`.**
- **Keep the read from rejecting:** run everything that can throw inside its `try`, and build a
  failure with `keepLastAnswer`.
- **Test lifetime with fake timers:** give each test its own project ID, and let no clear timer
  outlive the test.
- **Bind it in each of the six UI SDKs** with one call of their `bindResource` (and a row in the
  `RESOURCES` table of `sdk-qwik`), and re-export it from every widget entry.
- **Declare the hook in each `public-api.json`** under the resource word, on every `ui` and
  `widgets` entry.
- **Add one row to `client-sdk-contract/src/hooks.json`;** the contract spec and the shared cases
  read it, and each SDK's glue mounts the new kind ([ADR 090](../../docs/adrs/090-sdk-public-api-standard.md#adding-a-resource)).

Known limits of every resource hook, from
[ADR 090](../../docs/adrs/090-sdk-public-api-standard.md#known-limits):

- The first render of a client hook shows `loading` on the server and during hydration, and a cached answer
  shows after it, so Svelte and Angular may show `loading` for one frame when an answer is already cached.
- The server renders `loading` and does not send the session to the browser, because there is no server
  seeding yet.
- Mounted hooks read again only on `refresh()`, so a sign-in or sign-out in a flow that does not reload the
  page needs `refresh()`.
- In frameworks other than React, the options are read when the hook is created, so a changed reactive
  project or proxy path is not followed.
- The handle map keeps one handle per resolved project while that handle is held or still holds an answer; a forgotten handle leaves the map, and the next lookup creates a new one.

## The contract spec and its cache

- List every file `src/contract.spec.ts` reads in the `test` inputs of `turbo.json`;
  a file it reads but turbo does not hash lets a cached pass hide drift.
- `scripts/task-graph.test.mjs` fails when a change to an SDK's `public-api.json` or
  entry source does not move the hash of `@zitadel/sdk-core#test`.
- Locate packages from `import.meta.dirname`, never `process.cwd()`: a wrong
  directory makes the tables empty and the guards silently vanish.

## Session cookies

- **A session token needs no escaping in a cookie.** The server issues a JWE in compact form, and a
  JWT has the same shape: base64url segments joined by `.`, so it holds no `%`, `+` or `=`, and
  `serializeSessionCookie` writes the value raw in every SDK.
