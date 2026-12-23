# Agent Instructions — `packages/`

Rules for the packages without an `AGENTS.md` of their own: the SDKs
(`packages/sdk-*`), `packages/api` and `packages/config`. The SDKs that
re-export widgets, or whose widgets are re-exported, also have a short
`AGENTS.md` that says so; read it before changing their exports.

## The SDKs (`packages/sdk-*`)

`sdk-core` plus one package per framework. Every one is public, listed in
`PUBLIC_RELEASE_PACKAGES` and in the changesets `fixed` group: every observable
change needs a changeset, and the whole train versions together.

- **`sdk-core` is the shared contract**: JWT verification (`verifyJwt`),
  middleware primitives, runtime resolution, and the `ZitadelAuthSession` /
  `ZitadelAuthResult` types the SDKs re-export from `@zitadel/sdk-core/middleware`.
  Change a shared type there; never fork it into a framework package.
- **Exports are consumer contract**: removing or renaming an `exports` entry
  (`/server`, `/client`, `/types`, …) is a breaking change, and an addition
  needs a changeset. Never deep-import between SDKs; use their published
  entry points.
- **Framework runtimes are `peerDependencies`**, never `dependencies`: an SDK
  never pins its host framework. `src/__tests__/contract.test.ts` in `sdk-core` checks
  each README lists its peers.
- **TypeScript floor**: consumers need TypeScript 5.0 or newer.
  This is the one statement of it; READMEs link here.
- **Name a server entry after its framework.** A meta-framework SDK exposes the
  entry its framework asks for under the framework's own term, and a `create…`
  name is a factory that returns the handler ([ADR 090](../docs/adrs/090-sdk-public-api-standard.md)).
- **Write the reason for a handler name** in its `public-api.json` entry and in
  the TSDoc of the function.
- **Every meta-framework SDK re-exports the widgets of its UI SDK** from a
  `./components` entry (kind `widgets`); never remove, narrow or "deduplicate" it
  ([why](../docs/adrs/090-sdk-public-api-standard.md#widgets-come-through-the-framework-sdk)).
  `sdk-astro` has no UI SDK and no hooks: its `./components` entry is kind `other`, and
  nothing re-exports into it. `sdk-remix` has no UI SDK either: its widget components are its own,
  and its hooks take the component `handle` as their first argument.
- **Re-export widgets by name, never `export *`;** TanStack Start wraps the
  three widgets so they mount in the browser only.
- **Keep the UI SDK a runtime `dependency` of its framework SDK,** built first,
  and out of `./server` and `./client`, which load on edge runtimes.
- **Change `./components` in the same change** that adds or removes a widget name
  in a UI SDK; `sdk-core`'s contract spec fails when a name is missing.
- **Reach the API package only through `sdk-core`.** An SDK imports
  `@zitadel/sdk-core/config`, never `@zitadel/api`, and a name an app can see is
  declared by hand in `sdk-core`, never re-exported from the generated client.
- **Never put the codename "nextgen" in a public name, header, configuration
  key or text;** use Zitadel. The one exception is the `/__nextgen` proxy path.
- **Give a server SDK and `sdk-core` the same `vite.config.ts`** as the others built
  with it; it reads the entries and externals from `package.json`, so never edit one copy.
  `sdk-nuxt` is the exception ([why](sdk-nuxt/AGENTS.md#the-build)).
- **Keep `preserveModules` and `preserveModulesRoot: "src"` in that config**: one file per
  source file, at its `src` path, keeps each `"use client"` directive, as React server
  components need.
- **The same-origin proxy is the shared concept**: every SDK fronts the API
  through `/__nextgen/*` on the app's own origin
  ([ADR 036](../docs/adrs/036-api-credential-planes.md), ADR 005). Server SDKs
  implement it; SPA SDKs document a dev/deploy proxy (production guidance:
  [#560](https://github.com/zitadel/nextgen/issues/560)).
- **Edge entries are tested in the edge runtime**: an SDK entry that claims
  edge support has an `edge` project (`edgeProject()` in `@zitadel/vitest-config`,
  Vercel's `edge-runtime` VM) that runs only its edge specs. It fails at
  config load if none exists. Every edge project resolves with `workerd`, the
  condition Wrangler adds for Cloudflare Workers. A package adds a condition
  only where what it loads needs one: `react-server` and `edge-light` for
  Next, whose bundler adds both, and `worker` for Solid, which ships its server
  build under that name. Each carries a one-line comment saying why. Add an
  edge project only where the README claims edge, and leave Node-only entries
  out.
  An edge spec is named after its entry, `<entry>.edge.<spec|test>.<ext>`,
  sits where the package keeps the spec of that entry, uses the suffix of the
  package's own tests, and imports the built package by its name, as a
  consumer's bundler resolves it, never the source. It needs the package's
  `build` before it typechecks or runs.
  Every edge project declaration reads the same; the contract spec in
  `sdk-core` checks it.
- **Write shared cases once**, in `@zitadel/server-sdk-contract` or
  `@zitadel/client-sdk-contract`; an SDK's spec holds its glue and own cases.
- **One Agent Skill per framework SDK**, at `<pkg>/skills/<name>/SKILL.md`,
  plus `skills/zitadel-components/SKILL.md` for `@zitadel/components`; the
  top-level `skills/zitadel` routes to them. A new framework SDK adds its
  skill with the same sections and structure as the others.
- **Skills are discover-first**: they teach the integration pattern and send
  the reader to the package's README and types for props, exports and APIs,
  never listing them. A changed property updates the README or types; edit a
  skill only when the pattern changes.

### Documenting an SDK

The reference of every SDK is built from its doc comments, and a coding agent
may have nothing else to read. Rules for those comments:

- **Write every doc comment as a multi-line block**, never `/** text */`
  on one line, for each export, property, parameter, prop and event.
- **Say what it is, why it exists and when (not) to use it,** and what happens
  when unset or invalid.
- **Say which option wins** and what happens on the server, on the edge and
  while hydrating.
- **Put the caveats from the history in the comment, in words.** Read the
  commits of the symbol (`git log -S'<name>'`); never cite an issue, pull
  request or commit number.
- **Give every exported function, component, hook and options type an
  `@example`** that uses real imports and real prop names.
- **State only what you verified in the code.** Unsure: leave it out and list
  the symbol as "reason unknown" in the pull request.
- **Document a property that `sdk-core` defines once, in `sdk-core`.** An SDK
  documents only what is local to it, and links the rest with `{@link}`.
- **Link a name only where every SDK that shows the comment exports it.**
  Otherwise write it as a plain literal; TypeDoc fails on a dead link.
- **Build the references with `pnpm run docs:api`** at the root; a warning
  fails CI, and `test` does not run it, so run it before pushing an SDK change.
- **Document each member of an inline type literal** (a union member or a returned
  `{ redirect: Response }`), and fence examples as `ts`, `tsx`, `html` or `bash`:
  TypeDoc warns on an undocumented member and on any other fence language.
- **Keep each SDK's `typedoc.json` to its `name` and `entryPoints`** (Svelte also
  `tsconfig`); shared options live in the root `typedoc.base.json`.
- **Name every exported type by the rules** in [Naming of types](../docs/adrs/090-sdk-public-api-standard.md#naming-of-types);
  the prefix is `Zitadel`, without exception.
- **Describe a change to an SDK's exports** in its `public-api.json` and in
  [ADR 090](../docs/adrs/090-sdk-public-api-standard.md).

### Reviewing a change to an SDK

Check each rule on every SDK, and write its test once for all of them (see "Write
shared cases once" above).

- **A shared `describe` block is edited in every SDK at once.** `sdk-core`'s
  `contract.test.ts` requires blocks such as "a request with the internal auth header"
  word for word in each SDK, so put a case that only one SDK needs in its own block.
  Run that spec and `docs:api` before pushing.
- **Never hand-edit `pnpm-lock.yaml`;** run `pnpm install` and commit its result.
- **A renamed string fails silently.** A renamed export breaks the build; an old
  config key, env var, header, cookie, state key or file name is just ignored.
- **List every name an app can set,** not only exports: config keys, `NUXT_*` and
  `NUXT_PUBLIC_*` variables, runtime-config keys, `locals` keys, `useState` keys.
- **Refuse the old name or call it out under `**Breaking:**`.** `sdk-nuxt` throws in
  `refuseLegacyConfig` because an ignored `protectedRoutes` leaves pages open.
- **A fork with a shared name passes name and type checks.** Assert the SDK exports
  the shared function itself (`describeSharedConfigHelpers`, `describeClientEntry`).
- **An exported `*Props` type must be what the component accepts,** in that
  framework's idiom (props, Vue listeners, Angular inputs, Qwik `$` props).
- **Read a file's header comment and history before deleting it,** because it may
  record a constraint (`git log -S'<name>'`).
- **Deleting a test deletes its guard.** Name the invariant it held and keep the
  test if it still holds; drop it only when the behavior it pinned is gone.
- **`describeEdgeRender` is what covers the published entry,** because it imports
  the package by name; no SDK declares a `worker` key, so the edge lane loads the
  file a Node import loads.
- **A spec that imports `../index` proves nothing about the published entry,** and
  a name can still miss `dist`. Blank `dist` and watch a suite fail before trusting it.
- **`sdk-angular` calls no standard-attribute contract on purpose.** `class`, `id`,
  `data-*` and `aria-*` stay on its `zitadel-auth-*` host element, where the
  contract asserts them on the widget inside it.
- **`sdk-svelte` resolving source is correct, not a gap.** Its `exports` answers the
  `svelte` condition with `src/lib`, which is what a SvelteKit app resolves, and its
  `dist` build uses `$effect`, so aliasing a spec to `dist` only breaks it.
- **A test that reads other packages' files lists them in its turbo `inputs`,**
  or a cached pass hides drift; `scripts/task-graph.test.mjs` proves it per SDK.
- **`files` is an allowlist:** anything generated inside `dist` ships. Keep
  `dist/api-docs` out with `!dist/api-docs`; the contract spec checks every SDK.
- **`{@link module!name}` names the module after its file.** Renaming an entry file
  breaks the cover page; `docs:api` runs in CI and catches it.
- **Say "wrapper" for a component an SDK defines and "re-export" for one it passes
  through** (TanStack Start wraps; the others re-export).
- **A task added to the root `ci` script adds `<NONEXISTENT>` tasks** to every
  package without it; `scripts/task-graph.test.mjs` must ignore them.
- **Raising a peer floor moves the CLI detector floor,** the docs, the skill and the
  changeset's `**Breaking:**` paragraph with it.
- **Brace every control statement.** `biome lint --only=style/useBlockStatements`
  finds the rest.
- **`sdk-qwik` has no early-event buffer, by decision.** Its callbacks are lazy QRLs, so a
  terminal event can be missed or its async work cut off; the limit is documented in its TSDoc
  and README. Every other widget SDK carries the early-event case in `sdk-core`'s contract spec,
  and `LAZY_CALLBACK_SDKS` there names the exception.

- **Render `ZitadelSignedIn`/`ZitadelSignedOut` children bare,** with no wrapper element and no
  CSS hiding: a wrapper breaks tables and lists, and hidden widgets still run.
- **Keep Qwik's session components plain functions that return their children,** never a
  `component$`; the reason is on `SessionContent` in `sdk-qwik/src/index.tsx`.

### Naming hooks and reads

A browser hook inside a component is `use<Resource>` in React, Vue, Qwik, Solid and Svelte,
and `inject<Resource>` in Angular, with the same resource word everywhere.

- Reading state is a hook; doing something is a plain function (`signIn`, `signOut`), defined once in
  `sdk-core/session` and re-exported by every UI SDK and widget entry. Never add a hook for an action.
- The exception is a write on the user's own data: it is a one-word action that the `useMy<Resource>` hook
  returns beside `refresh`, such as `remove(id)` on `useMyConsents`, defined once in
  `sdk-core/src/resources/actions.ts`. Never add a top-level function or a new hook for it.
- Outside a component, browser code uses `sessionStore` or `userStore`, which every
  UI SDK exports; the self-data stores behind `useMy<Resource>` stay internal.
- Angular, Vue and React route guards decide in `guardRoute()` of `sdk-core`; an adapter only says
  which redirects led to a navigation. Run shared cases through `client-sdk-contract/route-guards`.
- The full-stack SDKs' `ensureAuthenticated` and `ensureUnauthenticated` decide in `sdk-core/middleware`; a
  wrapper only stops the request the way its framework does and stores `zitadelUndecided` beside `getAuth`'s state.
- `signIn()`, `ensureAuthenticated()` and `signedIn()` build the login page URL with `withLoginPageOptions()` of `sdk-core`, and
  `<zitadel-login>` reads the same query names from `@zitadel/api/runtime/sign-in-options`; a wrapper only forwards `accountName` and `purpose`.
- Angular also exposes both stores as root services (`ZitadelSessionService`,
  `ZitadelUserService`), because DI is how Angular code outside a component reads state.
- A server read runs only on the server: the session read is `getAuth`, and the
  signed-in person's own data comes from one signed-in client, `getMe()`.
- No UI or meta-framework SDK exports a browser one-shot read, and no two functions
  share a name.
- Write each hook as one call of its SDK's `bindResource` (`hooks/bind-resource.ts`;
  `useBindResource` in React); change the hook shape there, in all six SDKs.
- A new resource is a store, a hook per framework and a server read, all
  checked by the contract test ([#3489](https://github.com/zitadel/nextgen/issues/3489)).

`sdk-core` has rules of its own: [`sdk-core/AGENTS.md`](sdk-core/AGENTS.md).

## `packages/api`

The generated TypeScript client: orval output under `src/generated/`.
Regenerate it, never hand-edit it; the source is
[`apps/api/api/openapi/`](../apps/api/api/openapi/AGENTS.md). The runtime helpers in
`src/runtime/` (`configureZitadel()` from `@zitadel/api/config`, proxy-path
handling) are hand-written and the primary consumer surface.

## `packages/config`

Versioned local config schemas and defaults. The defaults are product:
`defaults/README-*.md` ship to npm and are copied into customer projects as
`.zitadel/{schemas,flows,branding}/README.md` (`src/readmes.ts`), so an edit
there is customer-facing (changeset, `fix:`/`feat:`, not `docs:`).
`defaults/default-login.json` is the authority for flow step shape; the
fixture-diff rule is in [`packages/api-mock/AGENTS.md`](api-mock/AGENTS.md).
