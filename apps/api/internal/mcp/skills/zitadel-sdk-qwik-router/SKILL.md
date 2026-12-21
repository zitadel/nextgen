---
name: zitadel-sdk-qwik-router
description: >-
  Integrate Zitadel authentication into an existing or custom Qwik Router app
  with @zitadel/sdk-qwik-router. Use when the user wants login, logout, session
  handling, or protected routes in a Qwik 2 (Qwik Router) app — adding the
  request handler, reading auth state in a `routeLoader$`, or rendering the
  `ZitadelLogin` / `ZitadelSession` widgets.
---

# @zitadel/sdk-qwik-router

A Qwik Router request handler and helpers that add Zitadel auth to a
Qwik 2 app. The handler proxies auth traffic same-origin under `/__nextgen`,
verifies the session JWT via JWKS on the server, stores the result on
`requestEvent.sharedMap`, and redirects unauthenticated requests on protected
routes. It also re-exports the widgets from `/components`, so one package is enough.

## When to use

Use this skill to wire Zitadel sign-in into a Qwik Router app, new or existing, or to
change a wiring that is already there. It covers the app's code. The project,
its secret, the env files and the login configuration come from
`zitadel project create` and `zitadel deploy`: the `zitadel-add-login` skill
takes you through the whole job and sends you here for the Qwik Router part.

## Install

```bash
pnpm add -D @zitadel/sdk-qwik-router@latest @zitadel/sdk-qwik@latest
```

Install both as **dev dependencies**: Qwik bundles `devDependencies` into the
server build and leaves `dependencies` external, and its optimizer compiles the
widgets of `@zitadel/sdk-qwik` (which `/components` re-exports) only when the app
lists the package itself. Peer deps: `@qwik.dev/core` and
`@qwik.dev/router`, both `^2.0.0-rc.6`. A Qwik 1 app (`@builder.io/qwik-city`)
must migrate to `@qwik.dev/*` first.

The project admits the app by its origin, so run the dev server on that port
and keep it there: add `--strictPort` to the `dev` script (`vite dev --port 5173
--strictPort`), or a server that finds the port taken moves to another one,
whose origin sign-in refuses.

## Integrate

**1. Request handler.** Add a root plugin, e.g. `src/routes/plugin@zitadel.ts`:

```ts
import { createZitadelOnRequest } from '@zitadel/sdk-qwik-router/server';

export const onRequest = createZitadelOnRequest({
  protectedRoutes: ['/admin', '/dashboard*'], // trailing * matches sub-paths
  loginPath: '/login',
});
```

`url` and `projectSecret` default to `ZITADEL_URL` and `ZITADEL_PROJECT_SECRET`,
read per request from Qwik Router's `requestEvent.env` (where Vite loads
`.env.local`), falling back to `process.env`; pass them only to override.
Sessions count only in the app's own project: `projectId`, else
`ZITADEL_PROJECT_ID`, else `PUBLIC_ZITADEL_PROJECT_ID`, read the same way. With
none set, nobody is signed in. To run
alongside your own handler, export an array: `[createZitadelOnRequest({...}), myOnRequest]`.

**2. Read auth server-side** with `getAuth(ev)` in a `routeLoader$`, action, or
endpoint:

```ts
import { routeLoader$ } from '@qwik.dev/router';
import { ensureAuthenticated } from '@zitadel/sdk-qwik-router/server';

export const useAuthLoader = routeLoader$((ev) => {
  const { session } = ensureAuthenticated(ev);
  return { userId: session.userId };
});
```

`ensureAuthenticated(ev)` returns the signed-in state, so `session` needs no null check. A signed-out visitor goes to `loginPath` (default: the `loginPath` of the middleware, else `/login`) with the page in `next`. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId`, such as `ensureAuthenticated(ev, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose` or `accountName` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. A session that cannot be judged yet answers `503` and never redirects. `ensureUnauthenticated(ev, { redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a sign-in pending through `auth_request` or `flow` stays. Keep `getAuth(ev)` for reading the state without stopping the request.

`protectedRoutes` only guards full page loads. To keep a route from rendering at
all without a session, export a loader like this one from the route itself —
Qwik Router runs it on the server for `<Link>` navigation too.

**3. Render the widgets** from `@zitadel/sdk-qwik-router/components`:

```tsx
import { component$ } from '@qwik.dev/core';
import { ZitadelLogin, configureZitadel } from '@zitadel/sdk-qwik-router/components';

const project = configureZitadel({
  projectId: import.meta.env.PUBLIC_ZITADEL_PROJECT_ID,
  proxyPath: '/__nextgen',
});

export default component$(() => (
  <ZitadelLogin project={project} purpose="login" postSignInUrl="/admin" />
));
```

`<ZitadelSession project={project} postSignOutUrl="/login" />` renders the
signed-in card with sign-out, and `<ZitadelLogout>` a sign-out control on its own.

## Widget props and events

`ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` from `@zitadel/sdk-qwik-router/components` are the `@zitadel/sdk-qwik` widgets, so read its skill for the widget props and events.

## Read these, don't guess

The package README at `node_modules/@zitadel/sdk-qwik-router/README.md` and the
`.d.ts` types under `dist/` (start at `dist/server.d.ts` and `dist/client.d.ts`
and follow their re-exports) are authoritative and versioned with the installed
package — read them before wiring anything, and let them override anything
remembered. This skill teaches the pattern, not a
full catalog of options or the shared JWT-verification pipeline (that lives in
`@zitadel/sdk-core`). For widget props and QRL callbacks, read
`node_modules/@zitadel/sdk-qwik/README.md` and its types. Check exact option
names and defaults against the installed version rather than assuming.

## Gotchas

- **Signing in and out from your own UI.** Call `signIn()` and `signOut()`, the plain functions the
  SDK exports beside its session read, from an event handler in the browser. They are not hooks. Do
  not build the login URL or call the sessions API by hand. The README has the options.
- **Qwik 2 only.** Imports come from `@qwik.dev/core` and `@qwik.dev/router`
  (not `@builder.io/qwik-city`); a Qwik 1 app will not satisfy the peer range.
- **Dev dependency, not dependency.** Qwik's starter `vite.config.ts` throws if a
  package is listed in both sections, and a regular dependency stays external to
  the server bundle.
- **Import widgets from `/components`, not `/server` or `/client`.** Those two
  entries load on edge runtimes and export no widgets.
- **Env comes from `requestEvent.env`.** Vite loads `.env.local` there, not onto
  `process.env`, so the handler reads it per request.
- **Client-side `<Link>` navigation skips the handler.** Without a route
  loader guard, only the `ZitadelSession` card sends a signed-out visitor away.

- Reading who is signed in from components: `useSession` from
  `@zitadel/sdk-qwik-router/components` (it takes no arguments). It reads in the
  browser only: on a server and during hydration it is `loading`, which is
  unknown, not signed out, and its `error` status means no answer yet, so never
  redirect to sign-in on `error` and keep no auth state of your own. A sign-out
  in place updates every component by itself: the hook shares the session with `signOut()` and the stock session and logout
  components, so it shows their sign-out without another read. It does not read again on the flow-complete event,
  which fires before the sign-in is exchanged for the session cookie; an app
  that completes a sign-in in place and exchanges the handoff itself calls
  `refresh` once its exchange is done. It reads the project that
  `configureZitadel()` set up in this browser page. In Qwik Router, a resumed
  page runs no module-scope code in the browser, so call `configureZitadel()`
  inside a `useVisibleTask$` with `{ strategy: "document-ready" }` in the
  component that renders the header. A mounted hook reads again when
  `configureZitadel()` stores a configuration for the first time. The README has the result fields
  and the statuses.

- To show UI only to signed-in or only to signed-out visitors, use `ZitadelSignedIn` and `ZitadelSignedOut` from `@zitadel/sdk-qwik-router/components`. They read the same session as `useSession`, and show neither on a server, while loading or when the first read failed. They are for display only, not access control: never put private data inside them. Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it. Do not put a `<Slot />` inside them: Qwik writes the slotted content into the page source while it is not shown. The component that you write them in must not need a value that exists only on the server, such as one from `useServerData`. Do not pass them to another component in a prop: Qwik cannot serialize them, and the server render fails. A `<Slot />` in that component works. On a server-rendered page, Qwik adds a hidden `<script>` element next to each of them, so sibling styles such as `:first-child`, `:last-child` and `:nth-child` count it.

- Reading only the signed-in user from components: `useUser` from
  `@zitadel/sdk-qwik-router/components` (it takes no arguments). It is the user
  view of the session: it shares the read of `useSession`, loads the same way
  and never carries a token. The README has the result fields and the statuses.