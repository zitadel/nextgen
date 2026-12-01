# ADR 090: One Public API Standard for Every SDK

> **Status:** Accepted
> **Date:** 2026-11-25
> **Context:** [ADR 036](036-api-credential-planes.md) (the same-origin proxy
> every SDK fronts); `packages/AGENTS.md` (the SDK rules)

## Decision

Every `@zitadel/sdk-*` package exports the same names for the same things,
from the same kinds of entry point, and where a name differs between SDKs the
difference has a stated reason. The standard below is the single statement of
it. The "SDK public API" block of `packages/sdk-core/src/contract.spec.ts`
fails when an SDK exports a name the standard does not allow or drops one it
requires, so an API change shows up as a diff in the pull request that makes
it and nowhere else.

There are two families.

1. **UI SDKs** (`sdk-solid`, `sdk-react`, `sdk-vue`, `sdk-svelte`, `sdk-qwik`,
   `sdk-angular`) have one entry, `.`, of kind `ui`.
2. **Meta-framework SDKs** (`sdk-next`, `sdk-tanstack-start`, `sdk-nuxt`,
   `sdk-sveltekit`, `sdk-qwik-router`, `sdk-solid-start`) have a `./server`
   entry (kind `server`), a `./client` entry (kind `client`) and a
   `./components` entry (kind `widgets`) that re-exports the widgets of the
   matching UI SDK (see "Widgets come through the framework SDK"). The widget
   entry has the same name, `./components`, in all six: an SDK never names it
   after its renderer (`./react`). Any other entry has kind `other` and states
   every name it exports. The handler sits on `./server` in five of them;
   `sdk-next` declares `zitadelMiddleware` and `createProxy` on a separate
   `./middleware` entry (kind `other`) and keeps its auth reader on `./server`.

## The names

| Kind | Required exports |
| --- | --- |
| `ui` | `ZitadelLogin`, `ZitadelLogout`, `ZitadelSession`, `ZitadelLoginProps`, `ZitadelLogoutProps`, `ZitadelSessionProps`, `ZitadelFlowStepDetail`, `ZitadelFlowInputDetail`, `ZitadelFlowCompleteDetail`, `ZitadelFlowRedirectDetail`, `ZitadelFlowErrorDetail`, `ZitadelSignoutDetail`, `ZitadelFlowPurpose`, `ZitadelFlowStep`, `ZitadelFlowBehavior`, `configureZitadel`, `getApi`, `getZitadelConfig`, `businessLocales`, `ZitadelProject`, `ZitadelConfig` |
| `widgets` | the components, the three props types, the six detail types and the three flow types of `ui` |
| `client` | `configureZitadel`, `getApi`, `getZitadelConfig`, `ZitadelProject`, `ZitadelConfig`, plus `businessLocales` when the SDK renders widgets |
| `server` | the auth reader the entry declares, `ZitadelMiddlewareOptions`, `ZitadelAuthSession`, `ZitadelAuthResult`, `ZitadelAuthState`, `ZitadelUnauthState`, `ZitadelClientAuthResult`, plus the handler when the entry declares one |
| `other` | nothing is required |

An SDK declares its entries in `packages/<sdk>/public-api.json`: each entry's
`source` file, its `kind`, whether it renders `widgets`, a `handler` and an `authReader`
where the entry has them (each a `name` and the `why` behind it), and `extras`,
the names it exports beyond the required ones because its framework needs them.
The contract spec requires every `exports` key of the package to be declared
and every export to be required or listed as an extra.

## The server entry is named after its framework

The meta-framework SDKs do not share one handler name, on purpose. Each one
exposes the entry its framework asks for, under the framework's own term, so
the call in a customer's project reads like the framework's documentation. A
name that starts with `create` is a factory: it is called once and returns the
framework's handler. A name without it handles the request itself. The reason
for each name sits in three places that must agree: the `why` in
`public-api.json`, the TSDoc of the function, and this table.

| SDK | Handler | Why it is called that |
| --- | --- | --- |
| `sdk-sveltekit` | `createZitadelHandle` | SvelteKit calls this hook `handle`: it is the `handle` export of `hooks.server.ts`, composed with `sequence()`. A factory, so `create`. |
| `sdk-qwik-router` | `createZitadelOnRequest` | A Qwik Router route file exports its server hook as `onRequest`. A factory, so `create`. |
| `sdk-tanstack-start` | `createZitadelRequestMiddleware` | TanStack Start has request middleware and function middleware; the name says which one. A factory, so `create`. |
| `sdk-solid-start` | `createZitadelMiddleware` | SolidStart registers middleware through `createMiddleware`; this factory returns the configuration object it takes. |
| `sdk-nuxt` | `createZitadelMiddleware` | Nuxt calls these server middleware; this factory returns the h3 event handler such a file exports. |
| `sdk-next` | `zitadelMiddleware` | Next.js runs the function that `middleware.ts` (`proxy.ts` from Next.js 16) exports, with each request. `zitadelMiddleware(request, options)` is that function and handles the request itself, so it is not a factory and has no `create`. `createProxy` is the factory. |

The auth reader is `getAuth(event)` in every SDK that is handed the
framework's event or context, which is synchronous. `sdk-next` differs in
signature only: `getAuth()` reads the request from Next.js's async context,
takes no request and is `async`.

In five SDKs the handler is exported from `./server`. `sdk-next` exports
`zitadelMiddleware` and `createProxy` from `./middleware`, as its
`public-api.json` declares.

A new SDK picks the name its framework uses, decides whether it is a factory
by what it returns, and writes the reason in the three places above.

## Widgets come through the framework SDK

Every meta-framework SDK exports the widgets and their types, so an app
imports everything Zitadel adds to its framework from one package. The widgets
themselves live in a UI SDK, and the framework SDK re-exports them **by name**
from a `./components` entry:

| Framework SDK | Re-exports the widgets of |
| --- | --- |
| `sdk-next`, `sdk-tanstack-start` | `sdk-react` |
| `sdk-sveltekit` | `sdk-svelte` |
| `sdk-qwik-router` | `sdk-qwik` |
| `sdk-solid-start` | `sdk-solid` |
| `sdk-nuxt` | `sdk-vue` |

`sdk-tanstack-start` is the one SDK whose `./components` entry does not re-export
the three components as they are: TanStack Start renders on the server and then
hydrates, so it wraps `ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` in a
client-only wrapper, and re-exports only the types and `businessLocales` by name.
Its `configureZitadel` is in `./client`.

The reasons, so that nobody removes the re-export as redundant:

- **One import path for an app.** An app that imports from the framework SDK
  does not change when a widget moves between packages; only the re-export
  line changes.
- **One rule, not two.** `sdk-next` and `sdk-tanstack-start` already worked
  this way, and the other four did not, which made the same name appear in
  one SDK's reference and be missing from its sibling's. The standard now
  says the same thing for all six.
- **The server entries stay light.** The widgets are in their own
  `./components` entry, never in `./server` or `./client`, because the server
  entries run on edge runtimes and must not pull the widget package and its
  custom-element registration into a server bundle.
- **Nothing breaks.** The names are added, and the UI SDKs keep every export
  they have, so an app that imports from the UI SDK keeps working. The CLI
  scaffolders for SvelteKit, SolidStart and Qwik Router import the widgets from
  the framework SDK's `./components` entry, as the Next.js and TanStack Start
  ones do, and still declare the UI SDK as a direct dependency of the app,
  because the Svelte and Solid Vite plugins and Qwik's optimizer find the
  libraries they compile in the app's own `package.json`.

Rules that follow:

- Re-export by name, never `export *`, as the rule below says. The contract
  spec lists the exact names (`widgets` kind) and fails when one is missing.
- The UI SDK is a runtime `dependency` of the framework SDK, not a peer, and
  the framework SDK's `build` and `dev` tasks depend on the UI SDK's build.
- A name added to or removed from a UI SDK's widget surface changes its
  framework SDKs' `./components` entries in the same change.
- `sdk-nuxt` also has a `./client` entry (the same configuration helpers every
  client entry has). Its `.` entry keeps registering the raw custom elements,
  so apps that use `<zitadel-login>` directly keep working.

## Rules

- **One props type per widget.** `ZitadelLoginProps` is the full type the
  component accepts in that SDK: the widget's own props, its callbacks, the
  standard HTML attributes and `ref`. The framework-suffixed names
  (`ZitadelLoginSolidProps`, `ZitadelLoginReactProps`, `ZitadelLoginSvelteProps`)
  and the `Zitadel*Config`, `Zitadel*Handlers` and `ZitadelWidgetAttributes`
  layers are not exported.
- **Angular's components have no `Component` suffix.** Angular's own style
  guide stopped asking for it in v20 and the CLI no longer generates it, so
  the classes are `ZitadelLogin`, `ZitadelLogout` and `ZitadelSession`, as in
  every other SDK. Their template selectors are `zitadel-auth-login`,
  `zitadel-auth-logout` and `zitadel-auth-session`, because `zitadel-login` and
  its siblings are the widgets' own element names.
- **Angular uses signal inputs only, and needs Angular 19 or newer.**
  The components declare `input()`, stable from Angular 19, in place of
  `@Input()`. The widgets' events are callback inputs named as every other SDK
  names them, `[onFlowComplete]="track"` and `[onSignout]="clear"`, and not
  `output()`: an output hands the detail to its subscribers and drops what they
  return, so it cannot forward an `async` handler's promise to the event
  detail's `waitUntil`, which is how every other SDK keeps the widget from
  navigating too early. Angular's `ZitadelLoginProps`, `ZitadelLogoutProps` and
  `ZitadelSessionProps` are therefore the shared config fields plus the shared
  handler props, one for one, like the other SDKs'. A spec in `sdk-angular`
  fails when a component's inputs and its Props type differ.
- **Angular uses the shared `configureZitadel`.** `sdk-angular` used to keep a
  local copy, because ng-packagr could not resolve the subpath-only exports of
  `@zitadel/api`. The package now builds with `vite` and `ngc` and imports
  `@zitadel/sdk-core/config` like every other SDK, so the constraint is gone and
  the function is the shared one: it registers the project once, and a later
  call with different values logs a warning and returns the first handle.
- **Nothing is re-exported by barrel.** An SDK names what it exports
  (`export type { … }`), never `export type *` or `export *` from another
  package. The helpers of `@zitadel/sdk-core/types` (`widgetTags`,
  `standardAttributes`, the `ZITADEL_*` constants, the `*EventMap` types) are
  `@internal` and never leave an SDK.
- **The API package is reached only through `sdk-core`.** The API package is
  generated from the OpenAPI document and changes with it, so only `sdk-core`
  sources import it. `sdk-core/src/config.ts` is the one seam: it declares `ZitadelProject`
  and `ZitadelConfig` itself and wraps `configureZitadel`, `getZitadelConfig`
  and `getApi`, and every SDK imports them from `@zitadel/sdk-core/config`.
- **No generated name or shape is public.** What an app can see is declared by
  hand in `sdk-core` and checked against the API in `types.spec.ts` and
  `config.spec.ts`. `ZitadelFlowPurpose` and `ZitadelFlowBehavior` must equal
  the API's unions, `ZitadelFlowStep` must be something every generated step
  can be read as, and the configuration types must be assignable both ways. An
  API change then breaks one check in `sdk-core`, where it is decided what the
  SDKs do, instead of changing the SDKs' public types unnoticed. `getApi` still
  returns the generated client; that type is the one generated name an SDK
  exposes, and it is documented as changing with the API. A first-party app
  that needs more of a step than `ZitadelFlowStep` promises, such as the
  console, names the generated type itself.
- **No SDK public name, header, configuration key or text uses the codename
  "nextgen".** It was the name of the alpha. Use Zitadel. The one exception is
  the `/__nextgen` proxy path, which the server also knows and which stays the
  default until the server and the SDKs change it together.
- **Renaming a string is not renaming an export.** A renamed export breaks the
  build, but a renamed config key, environment variable, runtime-config key,
  header, cookie, state key or file name is ignored by whoever still uses the old
  one. An SDK that takes settings from such a name refuses the old one at setup:
  `sdk-nuxt` throws in `refuseLegacyConfig`, from the module at build time and from
  the server handler at start, because an ignored
  `protectedRoutes` leaves pages open. The other SDKs take their settings in code,
  so an old name fails at build time there. Every renamed string is listed under
  Renames and in the changeset's `**Breaking:**` paragraph.
- **The generated API reference is not part of a package.** `files` is an
  allowlist, so everything TypeDoc writes inside `dist` would ship. Each SDK
  lists `!dist/api-docs`, and the contract spec checks that it does.
- **A shared property is tested once for every SDK.** The shared contract
  packages hold the case (`describeSharedConfigHelpers`, `describeClientEntry`),
  and each SDK calls it with the same lines, so a forked function with the shared
  name and types cannot pass.
- **Session reading is standard.** Every UI SDK and every widget entry exports
  the same session names, and the hook of each framework is declared in its
  `public-api.json`. See [Reading the session](#reading-the-session).

## Reading the session

Every UI SDK (`sdk-react`, `sdk-vue`, `sdk-svelte`, `sdk-solid`, `sdk-angular`, `sdk-qwik`) and every
widget entry (`./components`) exports the same session names, so an app that reads the session in
one framework reads it the same way in another. The required names are `sessionStore`,
`ZitadelSessionResult`, `ZitadelSessionSnapshot`, `ZitadelSessionStatus`, `ZitadelSessionError`,
`ZitadelSessionErrorCode`, `ZitadelSessionStore`, `ZitadelSessionStoreOptions` and `ZitadelClientSession`.
The shared read is `sessionStore` in `@zitadel/sdk-core/session`; each framework binds its reactivity to
it and adds nothing of its own, so a fork of the read cannot pass the contract spec.

Each SDK names its hook after its framework, and declares it in its `public-api.json` as `session` with
the reason, which the contract spec checks against the export:

| SDK | Hook | Reactive form of the snapshot fields |
| --- | --- | --- |
| `sdk-react` | `useSession` | plain fields, updated through `useSyncExternalStore` |
| `sdk-vue` | `useSession` | refs typed read-only (`toRefs` of a `shallowReactive` state) |
| `sdk-svelte` | `zitadelSession` | a readable Svelte store of the result, with `refresh` also on the store |
| `sdk-solid` | `createSession` | a Solid store read by property access, which must not be destructured |
| `sdk-angular` | `injectSession` | read-only signals, which must be called in an injection context |
| `sdk-qwik` | `useSession` | a Qwik store, started in a browser-only task, which must not be destructured before the JSX |

The meta-framework SDKs that re-export widgets re-export the hook of their UI SDK, with
`sessionStore` and the session types, from their `./components` entry: `sdk-next` and `sdk-tanstack-start`
re-export `useSession` from `sdk-react`, `sdk-nuxt` re-exports `useSession` from `sdk-vue`, `sdk-sveltekit`
re-exports `zitadelSession` from `sdk-svelte`, `sdk-solid-start` re-exports `createSession` from `sdk-solid`
and `sdk-qwik-router` re-exports `useSession` from `sdk-qwik`.

Every hook takes `ZitadelResourceOptions`, of which `ZitadelSessionStoreOptions` is an alias (`project`,
`projectId` and `proxyPath`, as the widgets take them, falling back to `configureZitadel()` and then to `/__nextgen`) and returns the snapshot's fields
(`status`, `session`, `error` and `isRefreshing`) and `refresh` in its framework's reactive form. The
`status` is `loading`, `authenticated`, `unauthenticated` or `error`. `loading` is unknown, not signed out:
on a server and during hydration every hook reports it and reads nothing, so the first client render
matches the server markup. `error` means that no answer exists yet, with the code `session.no_project`
(no project id is known, a misconfiguration) or `session.read_failed` (the server answered something other
than a session or a signed-out answer); a later failed refresh keeps the last answer and reports `error`
beside it. The result type is `ZitadelSessionResult` in every SDK, which in `sdk-react` was
`ZitadelUseSessionResult` before this rename. `refresh` resolves with the snapshot of the newest read and
never rejects. Sign-out can refresh the UI in place: the sign-out handler of the stock session card runs after the session cookie is cleared, so calling `refresh` there updates every component. The stock login widget sets the session cookie only when `post-sign-in-url` is set, after its flow-complete event, so a `refresh` inside the flow-complete handler reads the previous state; read the session after the next page load instead. The zero-argument form reads the project that `configureZitadel()` set up in this browser page. In Qwik Router, pass `project` or `projectId`, because a route's `configureZitadel()` call does not run in the browser.
Unsubscribing happens when the owner is destroyed.

Handles are keyed on the project the options resolve to, and the project is read per request:
`sessionStore()` and `sessionStore({ projectId })` share one handle once `configureZitadel()` has set up that
project, and each read resolves the project from the options and `configureZitadel()` at that moment, so a
handle created before `configureZitadel()` runs reads the configured project once it has run. React runs its function on every render, so changed options pick another handle. The
other frameworks run their hook once, when it is created, because their reactive primitives do not rerun it;
the options passed in are therefore the ones the hook reads with for its whole life.

A handle reads again only on `refresh()`. A change of the configuration does not restart a mounted handle: it
keeps its answer until the next `refresh()`, which reads the newly configured project. The store keeps its answer
for 1000 ms after the last subscription, refresh or wait lets go, with one timer per store: a subscriber that comes
back within that time cancels the timer, and the next leave starts it again, so the answer lives 1000 ms after the
final leave. A read never rejects: a configuration that cannot be read becomes the `error` snapshot with the code
`session.read_failed`.

Every session hook is one call of its framework's `bindResource` in `hooks/bind-resource.ts`, which has the
same shape in every SDK, in this order: the guard (`requireHookContext`), the store lookup, the framework's state
built from the `initial` snapshot, the subscription (an `update` callback and its `unsubscribe`), the `refresh`,
the cleanup and the return. Only the framework primitive differs. React names it `useBindResource`, because the
rules of hooks allow hook calls only in functions named `use…`. Qwik takes the resource's kind instead of the
lookup function and looks the store up again inside its browser-only task and its `refresh`, because a QRL
cannot capture a function.

### Known limits

- The first render of a client hook shows `loading` on the server and during hydration, and a cached answer
  shows after it, so Svelte and Angular may show `loading` for one frame when an answer is already cached.
- The server renders `loading` and does not send the session to the browser, because there is no server
  seeding yet.
- Mounted hooks read again only on `refresh()`, so a sign-in or sign-out in a flow that does not reload the
  page needs `refresh()`.
- In frameworks other than React, the options are read when the hook is created, so a changed reactive
  project or proxy path is not followed.
- The handle map keeps one handle per distinct options value for the page's lifetime.

## Reading the signed-in user

Every UI SDK exports a user hook beside its session hook, for code that needs only the signed-in identity: `useUser` in React, Vue and Qwik, `zitadelUser` in Svelte, `createUser` in Solid and `injectUser` in Angular. `userStore` is a resource store of its own, built like `sessionStore` on `createResourceStore`, whose read takes the session store's snapshot for the same options: its first read uses the session's answer when there is one and waits for the session's read otherwise, its `refresh` refreshes the session, and while it is in use it follows the session store. A page that uses both with the same options therefore makes one request; handles are keyed on the options as passed, and the project is read per request. It has the session store's lifetime: it reads again only on `refresh`, and keeps its answer for 1000 ms after the final leave. Each user hook is one call of the same `bindResource` as the session hook, with `userStore` in place of `sessionStore`, and takes `ZitadelResourceOptions`, the resource-neutral name of the session options, which every UI SDK and widget entry exports beside `userStore`, `ZitadelUserResult`, `ZitadelUserSnapshot` and `ZitadelUserStore`. Its status rules are those of the session hook, and its shared snapshot is frozen, so one component cannot change what another sees; the hook's result is typed read-only. `sdk-core` exports `userStore` for the same view outside components. The meta-framework SDKs re-export the hook and the store from their `components` entry, and the shared cases in `@zitadel/client-sdk-contract` run the same behaviour in every UI SDK.

## Adding a resource

A resource is a shared browser read that every UI SDK binds to a hook, like the session and the user. A new
resource is these changes, and the contract spec and the shared cases fail until all of them are in:

- the store, in `packages/sdk-core/src/hooks/<name>-store.ts`, built with `createKeyedResource` and
  `createResourceStore`;
- its export, in `packages/sdk-core/src/session.ts`;
- the hook in each of the six UI SDKs, one call of the SDK's `bindResource` (a row in the `RESOURCES` table of
  `sdk-qwik` too), and its re-export from every widget entry;
- the hook, declared under the resource word, on every `ui` and `widgets` entry of each SDK's `public-api.json`;
- one row in `packages/client-sdk-contract/src/hooks.json`, which names the store, its types, the file stem and
  the start of the hook summary;
- the glue of the shared cases in each UI SDK, which mounts the hook for the new kind.

## Naming of types

These rules apply to every exported type, interface and class of every SDK,
`sdk-core` included. Values are not renamed by them.

1. **Prefix every exported type with `Zitadel`.** An app imports from several
   SDKs and from auth libraries, and `AuthOptions`, `JwtPayload`,
   `ProxyHandler` and `AuthState` collide with them.
2. **Shape: `Zitadel<Noun>[<Qualifier>]<Suffix>`.** A widget name goes right
   after the prefix (`ZitadelLoginProps`), never after the suffix and never
   with a framework word.
3. **The suffix vocabulary is closed:** `Props`, `Config`, `Options`, `Detail`,
   `EventMap`, `Handlers`, `Result`, `State`, `Status`, `Error` and
   `ErrorCode`, `Snapshot`. Anything else needs a reason in the TSDoc.
4. **`Options` is named after the function, `Result` after the function that
   returns it** (`getSession`, `ZitadelGetSessionOptions`). Never `Input`,
   `Params`, `Args` or `Decision`.
5. **`Error` ends a name only for a failure:** a class extending `Error` with a
   stable `code`, or a plain `{ code, message }` reported as data. A code union
   is `<Name>ErrorCode`.
6. **Use `interface` for named object shapes, and `type` for unions,
   intersections, mapped and utility types, function types and tuples.**
7. **Every property of a type that an SDK hands to app code is `readonly`, and
   every array it accepts as input is `readonly T[]`.** An input type may widen
   later, and an output type may only gain fields.
8. **Properties are camelCase.** snake_case is allowed only on a field copied
   verbatim from the wire, and the TSDoc says so.
9. **Names are singular for one thing.** Plural is for a bag of callbacks
   (`Handlers`) or a bag of options that is a list.
10. **A type that stands in for a framework type keeps the framework word after
    the prefix** (`ZitadelQwikRequestEvent`). A type that a `createZitadel<X>`
    factory returns is `Zitadel<X>` where that is free.
11. **One stem has one meaning under one prefix.** `ZitadelSession` is the
    widget, `ZitadelAuthSession` is the server session with its token,
    `ZitadelClientSession` is the browser-safe one, and `ZitadelSessionStore*`
    is the browser store.
12. **List a rename** in Renames, in `public-api.json`, in the TSDoc, in the
    README and `SKILL.md` of every package that names it, and in the changeset's
    `**Breaking:**` paragraph.

## Renames

| Was | Is |
| --- | --- |
| `ZitadelLoginSolidProps`, `…ReactProps`, `…SvelteProps` (and Logout, Session) | `ZitadelLoginProps` (and Logout, Session) |
| `ZitadelLoginConfig`, `ZitadelLogoutConfig`, `ZitadelSessionConfig`, the `*Handlers` types, `ZitadelNavigationDetail`, `ZitadelWidgetAttributes` and `WithZitadelWidgetAttributes` as exports of a UI SDK | not exported; the config, handler and navigation types are in `@zitadel/sdk-core/types` |
| `ZitadelWidgetName`, `ZitadelWidgetTag`, `ZitadelStandardAttributeName`, `ZitadelStandardAttributes`, `ZitadelStandardAttributeProps` and the `Zitadel*EventMap` interfaces as exports of an SDK | not exported |
| the session, event and widget-name types in the `./components` entry of `sdk-tanstack-start` | not exported |
| `ZitadelLoginComponent`, `ZitadelLogoutComponent`, `ZitadelSessionComponent` (`sdk-angular`) | `ZitadelLogin`, `ZitadelLogout`, `ZitadelSession` |
| `CreateFlowBodyPurpose` (the type the API client is generated with) | `ZitadelFlowPurpose`, declared in `sdk-core` |
| `CreateFlow201Step` and `CreateFlow201StepComplete` as the types of an event's `step` and `behavior` | `ZitadelFlowStep` and `ZitadelFlowBehavior`, declared in `sdk-core` |
| `configureZitadel`, `getApi`, `getZitadelConfig`, `ZitadelProject`, `ZitadelConfig` from `@zitadel/api/config` | the same names from `@zitadel/sdk-core/config` |
| the `@zitadel/sdk-tanstack-start/react` widget entry | `@zitadel/sdk-tanstack-start/components`, the name every meta-framework SDK uses |
| `createNextgenHandle`, `createNextgenOnRequest`, `createNextgenRequestMiddleware`, `createNextgenMiddleware`, `nextgenMiddleware`, `handleNextgenRequest` | `createZitadelHandle`, `createZitadelOnRequest`, `createZitadelRequestMiddleware`, `createZitadelMiddleware`, `zitadelMiddleware`, `handleZitadelRequest` |
| `NextgenSession` | `ZitadelAuthSession` (`ZitadelSession` is the widget) |
| every exported type without the `Zitadel` prefix, for example `AuthState`, `AuthResult`, `ClientSession`, `SessionStore`, `JwtPayload`, `ProxyHandler`, `AuthOptions` | the same name with the `Zitadel` prefix |
| `ZitadelRequestDecision` | `ZitadelRequestResult` (rule 4) |
| `ZitadelRuntimeInput` | `ZitadelRuntimeOptions` (rule 4) |
| `QwikRequestEvent`, `QwikCookieValue`, `QwikCookieOptions`, `SolidFetchEvent`, `SolidMiddlewareConfig` | `ZitadelQwikRequestEvent`, `ZitadelQwikCookieValue`, `ZitadelQwikCookieOptions`, `ZitadelSolidFetchEvent`, `ZitadelSolidMiddlewareConfig` (rule 10) |
| `RequestMiddlewareContext` (`sdk-tanstack-start`) | `ZitadelRequestMiddlewareContext` |
| `UseSessionResult` | `ZitadelSessionResult`, the result of every session hook, named the same in every SDK |
| `GetSessionOptions` as an export of `sdk-react` | not re-exported by any UI SDK; it is `ZitadelGetSessionOptions` in `@zitadel/sdk-core/session` (rule 4) |
| `SessionError`, `SessionErrorCode`, `SessionStatus`, `SessionSnapshot`, `SessionStore`, `SessionStoreOptions` | the same names with the `Zitadel` prefix; they name the browser store (rule 11) |
| `ZitadelLoginProps`, `ZitadelLogoutProps`, `ZitadelSessionProps` of `sdk-angular`, which were the callback props of `sdk-core` | the inputs of each component only |
| `@Input()` and `@Output()` in `sdk-angular`, peers `@angular/core` and `@angular/common` `>=17` | `input()` and `output()`, peers `>=19` |
| the local `configureZitadel` of `sdk-angular` | the shared one from `@zitadel/sdk-core/config` |
| `NextgenMiddlewareOptions`, `NextgenProvider`, `NextgenHandle`, `NextgenRequestOptions`, `NextgenRequestDecision` | `ZitadelMiddlewareOptions`, `ZitadelProvider`, `ZitadelHandle`, `ZitadelRequestOptions`, `ZitadelRequestResult` |
| the `x-nextgen-auth-token` header, `nextgenAuth` on the request context, the Nuxt `nextgen` configuration key and `NUXT_NEXTGEN_*` variables, the `plugin@nextgen.ts` Qwik route | `x-zitadel-auth-token`, `zitadelAuth`, `zitadel`, `NUXT_ZITADEL_*`, `plugin@zitadel.ts` |
| the legacy `__nextgen_session` cookie handling in `sdk-core` | removed; the server already refuses that name |
| `runtimeConfig.public.nextgenProxyPath` and `nextgenApiBase` (Nuxt), and the `NUXT_PUBLIC_NEXTGEN_*` variables that set them | `zitadelProxyPath` and `zitadelApiBase`, and `NUXT_PUBLIC_ZITADEL_*`; the module and the server handler refuse the old ones |
| `useState("nextgen-auth")` (Nuxt) and the `nextgenAuth` key of `event.locals`, `event.context` and Qwik's shared map | `"zitadel-auth"` and `zitadelAuth` |

`sdk-angular` gains `getApi` and `getZitadelConfig`, and `sdk-next` gains
`getZitadelConfig`.

## Consequences

The renames break every app that imports the old names. The SDKs are not
public yet, and the CLI's scaffolders, the demos, the conformance fixtures and
the docs change in the same release, so no generated app uses an old name. An
app scaffolded earlier keeps `plugin@nextgen.ts` and the old imports until its
owner rescaffolds it.

What this ADR does not change, and a later one has to decide together with the
server: the `/__nextgen` proxy path, the server's `NEXTGEN_*` environment
variables, binary, image and data-directory names, the database schema, the Go
module path and the title of the OpenAPI document.
