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
   `sdk-angular`) have one entry, `.`, of kind `ui`. `sdk-angular` adds `./router`
   (kind `other`) for the code that needs its optional `@angular/router` peer.
2. **Meta-framework SDKs** (`sdk-next`, `sdk-tanstack-start`, `sdk-nuxt`,
   `sdk-sveltekit`, `sdk-qwik-router`, `sdk-solid-start`, `sdk-astro`,
   `sdk-remix`) have a `./server` entry (kind `server`), a `./client` entry
   (kind `client`) and a `./components` entry (kind `widgets`) that
   re-exports the widgets of the matching UI SDK (see "Widgets come through
   the framework SDK"). The widget
   entry has the same name, `./components`, in all six: an SDK never names it
   after its renderer (`./react`). Any other entry has kind `other` and states
   every name it exports. The handler sits on `./server` in six of them;
   `sdk-next` declares `zitadelMiddleware` and `createProxy` on a separate
   `./middleware` entry (kind `other`) and keeps its auth reader on `./server`.

## The names

| Kind | Required exports |
| --- | --- |
| `ui` | `ZitadelLogin`, `ZitadelLogout`, `ZitadelSession`, `ZitadelSignedIn`, `ZitadelSignedOut`, `ZitadelLoginProps`, `ZitadelLogoutProps`, `ZitadelSessionProps`, `ZitadelFlowStepDetail`, `ZitadelFlowInputDetail`, `ZitadelFlowCompleteDetail`, `ZitadelFlowRedirectDetail`, `ZitadelFlowErrorDetail`, `ZitadelSignoutDetail`, `ZitadelFlowPurpose`, `ZitadelFlowStep`, `ZitadelFlowBehavior`, `configureZitadel`, `getApi`, `getZitadelConfig`, `businessLocales`, `ZitadelProject`, `ZitadelConfig` |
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
| `sdk-astro` | `createZitadelMiddleware` | Astro calls this layer middleware: it is the `onRequest` export of `src/middleware.ts`, composed with `sequence()`. A factory, so `create`. |
| `sdk-remix` | `createZitadelMiddleware` | Remix 3 runs the middleware that the router's `middleware` list holds, and this factory returns one. A factory, so `create`. |

The auth reader is `getAuth(event)` in every SDK that is handed the
framework's event or context, which is synchronous. `sdk-next` differs in
signature only: `getAuth()` reads the request from Next.js's async context,
takes no request and is `async`.

In six SDKs the handler is exported from `./server`. `sdk-next` exports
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

`sdk-astro` and `sdk-remix` are the two SDKs with no UI SDK to re-export from. Astro has no
component lifecycle that a hook could attach to, so the SDK has no `use*` hook,
no widget wrapper and no `ZitadelSignedIn` or `ZitadelSignedOut`, and its
`./components` entry has kind `other`. That entry imports `@zitadel/components`
itself, so the `<zitadel-*>` elements register in the browser, and re-exports
`sessionStore`, `userStore`, `signIn`, `signOut`, `onSignedIn`, `onSignedOut`, `configureZitadel`,
`businessLocales` and the widget types by name. The stores are the ones the
hooks of every other SDK bind to, one per page, so two scripts or islands that
read them share one read. The server reads are `getAuth` and `getMe`.

`sdk-remix` implements the widget components itself and its `./components` entry
has kind `widgets`. Its hooks take the component handle as their first argument
(`useSession(handle)`) and keep the names of the other UI SDKs.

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
- **Angular's services keep the `Service` suffix.** `ZitadelSession` is the widget, so the
  injectable cannot take the bare name, and Angular's auth libraries name theirs `<X>Service`
  (`AuthService`, `MsalService`, `OidcSecurityService`). `ZitadelUserService` pairs with it.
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
- **Vue sets up the project in its app-wide place.** `sdk-vue` exports `zitadel()`, an app
  plugin used as `app.use(zitadel({ projectId }))` in `main.ts`, because `app.use` is where a Vue
  app takes app-wide configuration. It is a thin wrapper over `configureZitadel`, with its options
  and defaults, and it registers the project synchronously inside `install`.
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
`ZitadelSessionErrorCode`, `ZitadelSessionStore` and `ZitadelClientSession`.
The shared read is `sessionStore` in `@zitadel/sdk-core/session`; each framework binds its reactivity to
it and adds nothing of its own, so a fork of the read cannot pass the contract spec.

The hook is `useSession` in every UI SDK except Angular, whose hook is `injectSession`, and each SDK declares it in
its `public-api.json` as `session` with the reason, which the contract spec checks against the export. A hook that
reads state shared across the page is named `use*` in React, Vue, Qwik, Solid and Svelte libraries (Clerk's
`useSession` and `useUser` in React, Vue and Solid, `useSonner` in Svelte and Solid, `useWindowSize` in Solid
Primitives), and `inject*` in Angular ones (`injectQuery` in TanStack Query). `create*` is for code that makes new
state on every call, such as Solid's `createSignal` or TanStack's `createQuery`, which the session hook is not:
every component that calls it gets the one shared store.

| SDK | Hook | Reactive form of the snapshot fields |
| --- | --- | --- |
| `sdk-react` | `useSession` | plain fields, updated through `useSyncExternalStore` |
| `sdk-vue` | `useSession` | refs typed read-only (`toRefs` of a `shallowReactive` state) |
| `sdk-svelte` | `useSession` | a readable Svelte store of the result, with `refresh` also on the store |
| `sdk-solid` | `useSession` | a Solid store read by property access, which must not be destructured |
| `sdk-angular` | `injectSession` | read-only signals, which must be called in an injection context |
| `sdk-qwik` | `useSession` | a Qwik store, started in a browser-only task, which must not be destructured before the JSX |

Angular also exports the session and the user as `providedIn: 'root'` services, `ZitadelSessionService` and
`ZitadelUserService`, because Angular code outside a component reads state through dependency injection, and the `ZITADEL_SESSION_STORE` injection token, which the services, guards and hooks take their store from. They bind
the same stores. Every `inject*` call made in one environment injection context (a route guard, a resolver, a root
service) shares one subscription per store, which ends when that injector is destroyed. Its route guards `signedIn()` and `signedOut()` are on a second
entry, `./router` (kind `other`), so that `@angular/router` can stay an optional peer.

The meta-framework SDKs that re-export widgets re-export the hook of their UI SDK, with
`sessionStore` and the session types, from their `./components` entry: `sdk-next` and `sdk-tanstack-start`
re-export `useSession` from `sdk-react`, `sdk-nuxt` re-exports `useSession` from `sdk-vue`, `sdk-sveltekit`
re-exports `useSession` from `sdk-svelte`, `sdk-solid-start` re-exports `useSession` from `sdk-solid`
and `sdk-qwik-router` re-exports `useSession` from `sdk-qwik`.

Every UI SDK also exports `ZitadelSignedIn` and `ZitadelSignedOut`, which show
their content only while the status is `authenticated`, or only while it is
`unauthenticated`. In Angular they are structural directives. They take no props
and have no fallback: an app that renders `loading` or `error` uses the session
hook. Each one renders with its framework's own conditional over the session
hook, and asks `sessionGate` of `@zitadel/sdk-core/session` which of the two is
shown, so no SDK compares the status itself. Qwik's read `sessionStore` directly
instead of the hook: they are plain functions, which cannot call a hook, because
a `component$` would serialize their children or move them into a `<Slot />`. They are for display only, because
a framework may send content that is not shown to the browser. The
meta-framework SDKs re-export them on `./components`; TanStack Start needs no
client-only wrapper for them, because they render no custom element.

Every hook takes no arguments, except the Remix hooks, which take the component handle: the project and proxy path come only from `configureZitadel()`, and the
proxy path falls back to `/__nextgen`. It returns the snapshot's fields
(`status`, `session`, `error` and `isRefreshing`) and `refresh` in its framework's reactive form. The
`status` is `loading`, `authenticated`, `unauthenticated` or `error`. `loading` is unknown, not signed out:
on a server and during hydration every hook reports it and reads nothing, so the first client render
matches the server markup. `error` means that no answer exists yet, with the code `session.no_project`
(no project id is known, a misconfiguration) or `session.read_failed` (the server answered something other
than a session or a signed-out answer); a later failed refresh keeps the last answer and reports `error`
beside it. The result type is `ZitadelSessionResult` in every SDK, which in `sdk-react` was
`ZitadelUseSessionResult` before this rename. `refresh` reads again and resolves with the snapshot of the
newest read; an answer from a read that began earlier is never shown, and it never rejects. It reads the
project that `configureZitadel()` set up in this browser page. In Qwik Router, a resumed page runs no
module-scope code in the browser, so the app calls `configureZitadel()` inside a `useVisibleTask$` of the
component that renders the hook, and the hook reads again once that call runs.
Unsubscribing happens when the owner is destroyed.

The page holds one session per project, in `@zitadel/components/session`: the answer, the read of
`GET /sessions/me` and the sign-out. The session store, `signOut()` and the session and logout widgets all use it, so a
change made through any of them shows in the others without an event or another read. While a subscriber is
attached the answer is kept, so a subscriber that comes later reuses it instead of asking again.
`getSnapshot()` never starts a read; only subscribing, `settled()` and `refresh()` do, and a widget when it is attached.
`settled()` resolves once no read runs, reading first when the store has no answer.

A sign-out that revoked a session outranks every read that
started before it answered, and reads again if one of them started after it asked. A sign-out that found no session outranks every read, except one that started after
it asked and has already answered, because the user can sign in while `signOut()` waits for the server. A failed
read never replaces a sign-out's answer.

Besides `refresh()`, the session is read again in these cases. `configureZitadel()` dispatches `zitadel-configured` on
`document` when it stores a configuration for the first time, so a hook that showed `session.no_project`
moves to its real answer. `@zitadel/components` fires `zitadel-session-changed` on `document` when another tab signs
in or out, and when the Back button restores the page, so open tabs follow without a reload. `zitadel-signout` is a
notification for apps and nothing in the SDKs listens to it. The store does not read again on `zitadel-flow-complete`,
because that event fires before the sign-in is exchanged for the session cookie, and a read then would answer
signed out. A sign-in normally navigates (`post-sign-in-url`), so the next page reads fresh; an app that
completes a sign-in in place and exchanges the handoff itself calls `refresh()` once its exchange is done.
A failed first read is tried again by the next subscriber or `settled()`, and if it fails again the snapshot stays as it was. A
read never rejects: a configuration that cannot be read becomes the `error` snapshot with the code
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
- A sign-in completed in place, without navigating, needs `refresh()` once the app has exchanged the
  handoff, because the store does not read again on `zitadel-flow-complete`.
- Other tabs do not hear a sign-in whose handoff the app exchanges itself, or a sign-out made by the
  framework's middleware.

## Reading the signed-in user

Every UI SDK exports a user hook beside its session hook, for code that needs only the signed-in identity: `useUser` in every UI SDK except Angular, which has `injectUser`. `userStore` is the user view of the session store: the same atom's answer, with the user in place of the session, so a page that uses both makes one request. Its `refresh` and `settled` are the session store's, and it reads again whenever the session store does. Subscribing to the view starts the session store's read, and the answer is kept for the rest of the page's life, as the session store's is. Each user hook is one call of the same `bindResource` as the session hook, with `userStore` in place of `sessionStore`, and takes no arguments; every UI SDK and widget entry exports `userStore`, `ZitadelUserResult`, `ZitadelUserSnapshot` and `ZitadelUserStore`. Its status rules are those of the session hook, and its shared snapshot is frozen, so one component cannot change what another sees; the hook's result is typed read-only. `sdk-core` exports `userStore` for the same view outside components. The meta-framework SDKs re-export the hook and the store from their `components` entry.

Angular also exports `ZitadelSessionService` and `ZitadelUserService`, root-provided services over the same stores, for code that is not a component: a resolver, an interceptor or another service. The suffix is `Service` because `ZitadelSession` is the widget and Angular's auth libraries name an injectable `<X>Service`. A service has no render to wait for, so it is the one exception to the hydration rule above: it can show the answer in its first render if the answer arrived before it, and a component that must match the server markup reads the hook instead. The route guards `signedIn()` and `signedOut()` live on the optional `./router` entry, because `@angular/router` is an optional peer.

## Signing in and out

Reading state is a hook; doing something is a function. Every UI SDK and every widget entry exports `signIn`, `signOut`, `onSignedIn`, `onSignedOut` and the options types `ZitadelSignInOptions` and `ZitadelSignOutOptions`, which the contract spec requires of all of them. There is no `useSignIn` or `useSignOut`: an action holds no state for a framework to bind. Subscribing is a function too, so there is no hook for `onSignedIn` and `onSignedOut` either.

| Function | Options | Behavior |
| --- | --- | --- |
| `signIn` | `redirectTo`, `loginPath` (default `/login`) | navigates to `loginPath` with `?next=<redirectTo>`; `redirectTo` is a same-origin path, checked with the same rule `<zitadel-login>` uses to read `next` |
| `signOut` | `redirectTo` | revokes the session of the project of `configureZitadel()`; if that ended a session, or found the session of the shown user already gone, fires `zitadel-signout` on `document`, otherwise fires nothing; it tells the other tabs when it ended a session or found it already gone while the page showed a user, so an app listener can call `signOut()`; either way the widgets and the session store show signed out, because they share the page's session with it; then navigates to an http(s) `redirectTo`. Each request times out after 10 s; calls made at the same time share one request and only one fires the event |
| `onSignedIn` | `callback(session)` | calls `callback` with the session as `sessionStore()` holds it when the status changes from `unauthenticated` to `authenticated`; returns the function that stops listening |
| `onSignedOut` | `callback()` | calls `callback` when the status changes from `authenticated` to `unauthenticated`; returns the function that stops listening |

`onSignedIn` and `onSignedOut` listen to the session store, so a change is reported once however it happens: `signOut()`, a widget that signs in without leaving the page, another tab through the `zitadel-session` channel, or a read that finds a different answer. The first settled answer only sets the starting point, so a page that loads already signed in or signed out calls nothing, and `loading` and `error` change nothing. A change from one user straight to another calls `onSignedOut` first and then `onSignedIn`, and the session already shows the new user when `onSignedOut` runs, so do not sign the new user out there. A `signOut({ redirectTo })` that leaves the page is reported by `onSignedOut` before the page goes. `signIn()` navigates away, so the page that calls it hears nothing, and the page it reaches loads already signed in. A sign-in widget shows the session as `loading` while it reads the new user, which can remove signed-out content, so register `onSignedIn` outside it. A callback that throws is reported with `console.error` and stops neither the other callbacks nor the store. They may be called before `configureZitadel()` and start listening once the project is known. On a server they do nothing and return a function that does nothing. They change none of the existing events, props or store behavior.

All four live in `@zitadel/sdk-core/session` and are re-exported as they are; no SDK has an implementation of its own. `signOut` ends the session through `@zitadel/components/session`, as the widgets do, and speaks the same `zitadel-signout` event and `zitadel-session` channel as `<zitadel-logout>`. `@zitadel/api` stays the HTTP client and holds none of it.

## Route guards

Angular, Vue and React export the route guards `signedIn()` and `signedOut()` and their options types `ZitadelSignedInOptions` and `ZitadelSignedOutOptions`. All three decide in `guardRoute()` in `@zitadel/sdk-core/session`, which answers `open` or `redirect` and keeps a guard from redirecting twice in one chain of redirects. Each adapter only says which redirects led to a navigation (Angular's navigation id, Vue's `redirectedFrom`, and in React the last redirect of the current history entry, because a loader is told nothing) and turns the answer into what its router expects. The Vue and React guards take the minimal shape of the router's argument, so neither SDK has a router peer. The six full-stack SDKs protect routes with `protectedRoutes` in their server middleware, and guards need path routing.

The eight full-stack SDKs (Next.js, Nuxt, SvelteKit, SolidStart, TanStack Start, Qwik Router, Astro and Remix) also export `ensureAuthenticated()` and `ensureUnauthenticated()` beside `getAuth`, and the options types `ZitadelEnsureAuthenticatedOptions` and `ZitadelEnsureUnauthenticatedOptions`. Both decide in `decideEnsureAuthenticated()` and `decideEnsureUnauthenticated()` in `@zitadel/sdk-core/middleware`, which answer `open`, `redirect` or `unavailable`: a signed-out visitor goes to `loginPath` with `next`, a session that could not be judged is never redirected (it answers `503`, and Next.js throws `E_ZITADEL_ENSURE_SESSION_UNKNOWN` because a page cannot set a status), and a signed-in visitor leaves a sign-in page for `redirectTo` unless a sign-in is pending. Each wrapper only stops the request the way its framework does. Astro cannot throw a redirect, so its functions return `{ redirect: Response }` instead. The browser-only SDKs keep their guards and gates.

The sign-in options `accountName`, `flowPurpose` and `teamId` are accepted by `signIn()`, by `ensureAuthenticated()`, by the `signedIn()` guards and by every `ZitadelLogin` wrapper, with the same names in every SDK. `signIn()` and the guards put them on the login page URL as `account_name`, `flow_purpose` and `team_id` next to `next`, built by `withLoginPageOptions()` in `@zitadel/sdk-core`; a bad value is refused with `E_ZITADEL_NAVIGATION_REFUSED` and the message never holds the account name. `<zitadel-login>` reads the same parameters from `@zitadel/api/runtime/sign-in-options`, so both sides name them once, lets its `account-name`, `flow-purpose` and `team-id` attributes win over the URL, and ignores an invalid URL value. The account name is visible in the URL and in logs, and carries no secret.

## Reading the signed-in person's own data

Every UI SDK has one hook per self read, `useMy<Resource>` (`injectMy<Resource>` in Angular), such as `useMyProfile` and `useMySessions`, each one call of `bindResource(hook, kind, options)`. The stores behind them stay inside `sdk-core`: an export can be added later without a breaking change, and a removal cannot. The data keeps the generated types. On the server, every meta-framework SDK has one `getMe()` beside `getAuth`, like Clerk's `currentUser()`: it resolves to `null` when nobody is signed in, and otherwise to one signed-in client with a method per self read, named after the hook without `useMy` (`me.profile()`, `me.sessions()`). It never exposes the raw API client. A hook that has a write returns it beside `refresh`, as a one-word action: `update(fields)` on the profile, `signOut(id)` on the sessions, `rename(id, name)` and `remove(id)` on the passkeys, and `remove(id)` on the consents and the access tokens. Each action lives once in `sdk-core`, sends the CSRF token the session cookie needs, reads again every live store of its kind when it succeeds, and throws a `ZitadelRuntimeError` with an `E_ZITADEL_ACTION_*` code; a framework only exposes it. A hook gets an action only when the API has the operation, so the identity links have none.

## Adding a resource

A resource is a shared browser read that every UI SDK binds to a hook, like the session and the user. A new
resource is these changes, and the contract spec fails until all of them are in:

- the store, in `packages/sdk-core/src/hooks/<name>-store.ts`: a `create<Name>Store()` factory, and one store per page built from it, whose function takes no arguments;
- its export, in `packages/sdk-core/src/session.ts`;
- the hook in each of the six UI SDKs, one call of the SDK's `bindResource`, and its re-export from every widget entry;
- the hook, declared under the resource word, on every `ui` and `widgets` entry of each SDK's `public-api.json`.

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
   returns it** (`signOut`, `ZitadelSignOutOptions`). Never `Input`,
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
| `GetSessionOptions` as an export of `sdk-react` | none: `getSession` and its options are removed; read the session with `sessionStore()` |
| `SessionError`, `SessionErrorCode`, `SessionStatus`, `SessionSnapshot`, `SessionStore` | the same names with the `Zitadel` prefix; they name the browser store (rule 11) |
| `SessionStoreOptions`, and the options of `sessionStore()` and of every session hook | none: the store and the hooks take no arguments and read the project from `configureZitadel()` |
| `auth()` (`sdk-next`) | `getAuth()`, the name of every server read |
| `getSession()` from `@zitadel/sdk-next/session` | `useSession()` and `sessionStore()` from `@zitadel/sdk-next/components`; the `session` entry keeps only the client-safe types |
| `ZitadelLoginProps`, `ZitadelLogoutProps`, `ZitadelSessionProps` of `sdk-angular`, which were the callback props of `sdk-core` | the inputs of each component only |
| `@Input()` and `@Output()` in `sdk-angular`, peers `@angular/core` and `@angular/common` `>=17` | `input()` and `output()`, peers `>=19` |
| the local `configureZitadel` of `sdk-angular` | the shared one from `@zitadel/sdk-core/config` |
| `NextgenMiddlewareOptions`, `NextgenProvider`, `NextgenHandle`, `NextgenRequestOptions`, `NextgenRequestDecision` | `ZitadelMiddlewareOptions`, `ZitadelProvider`, `ZitadelHandle`, `ZitadelRequestOptions`, `ZitadelRequestResult` |
| the `x-nextgen-auth-token` header, `nextgenAuth` on the request context, the Nuxt `nextgen` configuration key and `NUXT_NEXTGEN_*` variables, the `plugin@nextgen.ts` Qwik route | `x-zitadel-auth-token`, `zitadelAuth`, `zitadel`, `NUXT_ZITADEL_*`, `plugin@zitadel.ts` |
| the legacy `__nextgen_session` cookie handling in `sdk-core` | removed; the server already refuses that name |
| `runtimeConfig.public.nextgenProxyPath` and `nextgenApiBase` (Nuxt), and the `NUXT_PUBLIC_NEXTGEN_*` variables that set them | `zitadelProxyPath` and `zitadelApiBase`, and `NUXT_PUBLIC_ZITADEL_*`; the module and the server handler refuse the old ones |
| `useState("nextgen-auth")` (Nuxt) and the `nextgenAuth` key of `event.locals`, `event.context` and Qwik's shared map | `"zitadel-auth"` and `zitadelAuth` |

`sdk-angular` gains `getApi` and `getZitadelConfig`, and `sdk-next` gains
`getZitadelConfig`. `sdk-angular` also gains `provideZitadel`, the one-place setup that
registers the project in `ApplicationConfig.providers`, so the project does not need to be
passed to each widget; it stays a thin wrapper over `configureZitadel`.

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
