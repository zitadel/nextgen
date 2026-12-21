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
- **Keep the generated data types for self data** (`useMy<Resource>` and
  `getMe()`), so the SDK does not track the OpenAPI document by hand.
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

## Adding a store

A store is one shared browser read, like `sessionStore`: a `create<Name>Store()` factory in
`src/hooks/<name>-store.ts`, and the page's one store built from it, kept for the life of the page.

- **Build every account read on `createStore()` in `src/hooks/store.ts`,** which wraps the one `Store` of
  `@zitadel/components/session`; never write another read engine. The session store is the exception:
  it holds no answer and no read of its own, only the shape of the page session's.
- **Account stores are the exception:** `src/resources/me.ts` keeps one internal store per kind and
  options, keyed by the sorted options; they take options, are never exported, read again when the session
  store's user changes, and are released through `mounted` (nanostores' `onMount`) once unused.
- **Keep a store's state inside its factory,** read on the first subscribe, `settled()` or `refresh()`
  and never reset; never key, reference-count or time a store by hand.
- **Give the page's store function no arguments.** It builds its store from `configureZitadel()` and
  `document`; only the `@internal` factory takes them.
- **Export the store, its factory and its types from `src/session.ts`.**
- **Keep the read from rejecting:** run everything that can throw inside its `try`, and publish a
  failure through a helper that keeps the last answer.
- **Give each sdk-core store test a store of its own** from the factory, with its own `EventTarget`,
  so no test depends on another's answer.
- **Arrange an SDK test's answer with `applySession(...)` and `refresh()`,** never by resetting the
  store, and give each test file one configured project, since `configureZitadel()` is write-once.

## Adding an action

An action is a write that a `useMy<Resource>` hook returns beside `refresh`, such as `remove(id)`.

- **Define it once in `src/resources/actions.ts`,** as a function of `passkeyActions()` or its siblings, and
  list it in `ZitadelResourceActions` and the `ACTIONS` table of `src/hooks/resource-binding.ts`; a
  framework only spreads `binding.actions` and never adds logic.
- **Run every write through `write()`:** it refuses a server and a missing project, sends the session's
  CSRF token, turns a failure into a `ZitadelRuntimeError` and reads again the stores that the write changes.
- **Name what a write changes** in the list you pass to `write()`, so a hook of another kind that shows the
  same data, such as the sessions after a passkey is removed, reads again too.
- **Document each new code on `ZitadelRuntimeError`,** and add the operation to the operation-table test in
  `me.test.ts`.

Known limits of every resource hook, from
[ADR 090](../../docs/adrs/090-sdk-public-api-standard.md#known-limits):

- The first render of a client hook shows `loading` on the server and during hydration, and a cached answer
  shows after it, so Svelte and Angular may show `loading` for one frame when an answer is already cached.
- The server renders `loading` and does not send the session to the browser, because there is no server
  seeding yet.
- The session store is a view of `Session` from `@zitadel/components/session`, and account stores follow it.
  Nothing listens to `zitadel-signout`, and nothing reads on `zitadel-flow-complete`.
- A host that does its own handoff exchange calls `refresh()` after it. Other tabs do not hear that sign-in.
- `onSignedIn` and `onSignedOut` are views of the session store: they report only a change after its first settled
  answer, so a page that loads signed in or out calls nothing.
- A sign-out through the middleware's sign-out route reaches no other tab; only the components and `signOut()` announce one.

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
