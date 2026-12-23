# Agent Instructions — `packages/components`

The Lit atoms (`<zl-*>`) and the orchestrators under `src/orchestrator/`
(`<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`). Consumer docs:
[`README.md`](README.md). To add an atom, follow the recipe in
[`apps/storybook/AGENTS.md`](../../apps/storybook/AGENTS.md).

## Theming and types

- The theme mode is resolved in `src/orchestrator/theme-controller.ts` and
  `surface.ts`, strongest first: the page's `theme` property, the branding's
  `theme.mode`, the variant's default (amended ADR 014 §5). Orchestrator CSS
  uses the semantic tokens, never a mode-specific colour.
- Wire shapes come from `@zitadel/api/generated/model`, and the orchestrator
  stores them as they are. Never add a shadow type that mirrors orval; if the
  wire shape is unusable, fix `packages/api/orval.config.ts`.
- The server knows no screens: it answers what the person can do next.
  `src/orchestrator/sign-in-driver.ts` alone turns an answer into a screen
  (`LoginStep` in `step.ts`), and the element and the templates only render
  steps. A new screen or a new action starts there, with its outline in
  `sign-in-driver.spec.ts`.
- An option of `<zitadel-login>` changes how the login looks, never what a
  person has to prove: that is a setting of the project.
- `src/orchestrator/branding.ts` aliases the generated branding model;
  `attribution` is its one client extension. A new appearance key goes into
  `apps/api/api/openapi/` first.
- The orchestrator calls the API through `src/orchestrator/api-client.ts`,
  configured with `configureZitadel(...)` from `@zitadel/api/config`. There is
  no `api-base` attribute.

## Session

- Read and end a session only through [`Session`](src/state/domains/session/session.ts): the widgets, the SDKs'
  session store and `signOut()` share it. A widget's controller keeps only what it renders; never sync a copy of the answer with events.
- Reach the page's one [`SessionBroadcast`](src/session/broadcast.ts) with `SessionBroadcast.shared()`;
  in a unit test, construct your own with a real channel and target.
- Without `BroadcastChannel` a tab hears no other tab. This is intentional: add no fallback and no polyfill.

## Source conventions

- Declare every `@property` and `@state` with `accessor`
  (`@property() accessor name = "";`). A plain field shadows Lit's accessor
  under `useDefineForClassFields` (Vite, tsdown, esbuild), and changes are
  silently missed.
- The orchestrator elements take `property` from `src/internal/property.ts`,
  not `lit/decorators.js`: assigning `undefined` or `null` restores the
  default, so framework wrappers can pass unset props through.
- An atom that holds a value extends `FormAtom` (`src/internal/form-atom.ts`),
  which owns `ElementInternals`, focus delegation, reset, restore and
  `<fieldset disabled>`. Never hand-roll form association; the decision is in
  [`form-participation.md`](../../docs/design/branding/form-participation.md).
- Pass `toggleAttribute` and `classList.toggle` a real boolean, never a bare
  property: `undefined` toggles on every render, and wrappers assign
  `undefined` for unset props where TypeScript cannot see it.
- Never call `CSS.escape` in runtime code: jsdom does not ship it.
- Atom CSS references `var(--zl-*)`; a Lit `css` template uses the `t` helper
  (`src/styles/tokens.ts`). New tokens belong in `@zitadel/design-tokens`.
- A new attribute or part on an atom goes into its manifest
  (`src/manifests.ts`): the sanitiser's allowlist and `exportparts` derive
  from `manifestRegistry`, so an unlisted part is unreachable.
- Never mutate `innerHTML`; only the orchestrator renders Liquid output, with
  `unsafeHTML` inside `render()`.
- Coordinate before adding a `template` accessor to `<zitadel-login>`: it
  changes the public surface.
- `src/server.ts` is what the package root resolves to on edge runtimes
  (`workerd`, `worker` or `edge-light` together with `browser`): it must never
  import Lit, directly or through another module. `server.spec.ts` proves it against the built `dist/`.
- Comments explain why, not what.

### Input atoms expose a real native control

Agents, Playwright, password managers and screen readers drive native controls
and the accessibility tree, not ARIA widgets hand-rolled in shadow DOM.

- The operable control is native: `<zl-field>` an `<input>`, `<zl-checkbox>`
  an `<input type="checkbox">`, `<zl-select>` a `<select>` with real
  `<option>`s.
- It carries `data-testid="zitadel-<kind>-<name>"`, re-dispatches a composed
  `change` (and `input`) across the shadow boundary, and keeps
  `setFormValue()` in sync on every change.
- Hide it with `opacity: 0` and `pointer-events: none`, never `display: none`,
  `visibility: hidden` or `aria-hidden`.
- Styling it cannot take (a custom popup) is a pointer-only layer:
  `aria-hidden`, out of the tab order, its state in `data-*` hooks.
  `<zl-select>` is the reference.

## Secrets and events

The widget never broadcasts a password or one-time-code value through its own events: `zitadel-login-input` is not dispatched for a field whose type is `password` or whose autocomplete is `current-password`, `new-password` or `one-time-code`, and the internal `zl-input`, `zl-change` and `zl-passkey-result` events are emitted `{ composed: false }` so they stay inside the widget. It does not, and cannot, hide the input from other scripts on the same page.

## Tests

- `pnpm test` runs the projects of `vitest.config.ts`: `unit` (jsdom),
  `edge` and `browser` (Chromium, `*.browser.spec.ts`). `pnpm test:unit` is the fast lane;
  `pnpm test:browser` runs the browser project alone.
- The `edge` project runs `*.edge.spec.ts` inside the `edge-runtime` VM
  (`edgeProject()` in `@zitadel/vitest-config`). Only `src/server.ts`, which exists
  for the edge, has one; it imports the built `dist/server.mjs`.
- Put a test in the lowest project that proves it (the ladder in
  [`packages/testing/AGENTS.md`](../testing/AGENTS.md#which-layer-a-test-belongs-in)):
  form association and focus in `browser`, markup and ARIA in `unit`.
- A new atom ships with a manifest entry, a unit spec, a browser spec if it
  takes input, and a spec that the sanitiser keeps it.
- Mock the sign-in calls with `setupMockHandlers()` from `@zitadel/api-mock`, never
  hand-rolled handlers.
- The sign-in handover (exchange, `Set-Cookie`, navigation) is covered by the
  demo e2e lanes. After touching `maybeCompleteSignIn` or `postSignInUrl`, run
  both: each exercises a different SDK middleware.
- The demos load this package's `dist/`: in a manual loop, run
  `turbo run build --filter=@zitadel/components` after an orchestrator change.

### The browser project's cold start

A cold run pre-bundles a large graph for 60–120 s or more before the first
test; a warm `.vitest` cache brings that down to seconds.

- Let it stream: a buffering filter such as `tail` makes it look frozen.
- Never kill a run and retry at once: a stray Chromium and Vite server keep
  the port (`Port … is in use`). Clear them first:
  `pkill -f vitest; pkill -f chrome-headless-shell`.
- One file: `corepack pnpm --filter @zitadel/components exec vitest run --project browser <name>`.
- A `0` exit is authoritative even when the summary line does not flush.

## Build

`tsdown.config.ts` keeps `lit`, `@lit/task`, `liquidjs`, `dompurify` and `lucide` external
in the library build so consumers share one copy; never bundle them there.

## Bundle size

Everything the package root reaches lands in every SDK app's main chunk.

- Load `liquidjs`, `dompurify` and every dictionary but `en` only through
  `import()` (`liquid.ts`, `sanitiser/dompurify.ts`, `locales/translations.ts`).
- Never re-export `de`, `it` or `builtinLocales` from the root: a static export keeps
  them in every bundle; their home is `@zitadel/components/locales`.
- Add a language as `locales/<code>.ts`, one loader in `BUILTIN`
  (`locales/translations.ts`) and one entry in `builtinLocales` (`src/locales.ts`);
  `translations.spec.ts` fails when the two disagree. Resolve texts only through `Translations`.
- Import an API endpoint by name in `api-client.ts` and call it with the widget's
  `ZitadelClient`; never through `createZitadelClient`, whose object of every
  operation defeats tree-shaking.
- Allow a tag or attribute in `sanitiser/allowlist.ts`, for both sanitisers; never list a
  `data-*` attribute or one twice: `setHTML()` rejects the whole configuration.
- `sanitiser/browser-defaults.json` is the browser's `new Sanitizer().get()`; DOMPurify
  (Safari) enforces it with the allowlist. `config.browser.spec.ts` fails when Chromium's
  defaults change: export the new ones and commit them.
