---
name: zitadel-sdk-remix
description: >-
  Integrate Zitadel authentication into an existing or custom Remix 3 app with
  @zitadel/sdk-remix. Use when the user wants login, logout, session handling,
  or protected routes in a Remix 3 app: adding the middleware to the router,
  reading auth state in an action or component, or rendering the
  `ZitadelLogin` and `ZitadelSession` components.
---

# @zitadel/sdk-remix

A Remix middleware and helpers that add Zitadel auth to a Remix app. The
middleware proxies auth traffic same-origin under `/__nextgen`, verifies the
session JWT via JWKS on the server, stores the result on the router context,
and redirects unauthenticated requests on protected routes. `/components`
holds the widget components and the hooks, so one package is enough.

## When to use

Use this skill to wire Zitadel sign-in into a Remix app, new or existing, or to
change a wiring that is already there. It covers the app's code. The project,
its secret, the env files and the login configuration come from
`zitadel project create` and `zitadel deploy`: the `zitadel-add-login` skill
takes you through the whole job and sends you here for the Remix part.

## Install

```bash
pnpm add @zitadel/sdk-remix@latest
```

Peer deps: `remix ^3.5.0`. Create the project with the CLI in the app's
directory. It writes `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and
`ZITADEL_PROJECT_SECRET` to `.env.local`, and with `--public-prefix PUBLIC_`
also `PUBLIC_ZITADEL_PROJECT_ID`. Use the origin of the dev server.
Do not invent a value for any of them. A Remix server runs on plain Node,
which does not read `.env.local`: start it with
`node --env-file-if-exists=.env.local`.

## Integrate

**1. Server middleware.** Create the middleware once and put it in the router's
`middleware` list, before any route that reads the session. Read the three
settings from `process.env`:

```ts
createZitadelMiddleware({
  url: process.env.ZITADEL_URL,
  projectId: process.env.ZITADEL_PROJECT_ID,
  projectSecret: process.env.ZITADEL_PROJECT_SECRET,
  protectedRoutes: ['/profile'], // trailing * matches sub-paths
  loginPath: '/login',
}),
```

Sessions count only in the app's own project: `projectId`, else
`ZITADEL_PROJECT_ID`, else `PUBLIC_ZITADEL_PROJECT_ID`. With none set, nobody is
signed in.

**2. Read auth server-side** with `ensureAuthenticated(context)` in an action or
loader, which returns the signed-in state, so `session` needs no null check. Forward
only client-safe fields to the page, never the raw token. `getMe(context)` reads the
signed-in user's own data, and resolves to `null` when nobody is signed in.

```ts
import { ensureAuthenticated } from '@zitadel/sdk-remix/server';

const { session } = ensureAuthenticated(context);
```

A signed-out visitor is redirected with `303` to `loginPath` (default: the `loginPath` of the middleware, else `/login`) with the page in `next`. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. A session that cannot be judged yet answers `503` and never redirects. `ensureUnauthenticated(context, { redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a sign-in pending through `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account` stays. Keep `getAuth(context)` in a component that only reads the state.

`protectedRoutes` redirects a signed-out request for a listed route to
`loginPath`, and the route answers `503` when the backend cannot say whether
the session is live.

**3. Render the widgets** from `@zitadel/sdk-remix/components`. Allow the SDK's
package and define `process.env.NODE_ENV` for browser code in the
`createAssetServer` configuration, so the browser can load the elements:

```ts
const nodeEnv = process.env.NODE_ENV ?? 'development';

allowPackages: ['remix', '@zitadel/sdk-remix'],
scripts: {
  define: {
    'process.env.NODE_ENV': JSON.stringify(nodeEnv),
    'process.env.PUBLIC_ZITADEL_PROJECT_ID': JSON.stringify(process.env.PUBLIC_ZITADEL_PROJECT_ID ?? ''),
  },
},
```

In the client entry, import the components entry and call `configureZitadel()`.
The elements, the hooks, `signIn` and `signOut` all read the project from it.
Then render the components:

```ts
import { configureZitadel } from '@zitadel/sdk-remix/components';

configureZitadel({
  projectId: process.env.PUBLIC_ZITADEL_PROJECT_ID ?? '',
  proxyPath: '/__nextgen',
});
```

```tsx
import { ZitadelLogin } from '@zitadel/sdk-remix/components';

<ZitadelLogin postSignInUrl="/profile" />
```

**4. Read the session in components** with `useSession(handle)` and
`useUser(handle)` from `@zitadel/sdk-remix/components`. Remix components receive a
`handle`, and each hook takes it as its first argument. Call them in the
component's setup scope. Import `signIn` and `signOut` from
`@zitadel/sdk-remix/components` in an event handler, and the shared
`sessionStore` and `userStore` in any other browser code.

## Widget props and events

The components are `ZitadelLogin`, `ZitadelLogout`, `ZitadelSession`,
`ZitadelSignedIn` and `ZitadelSignedOut`. Their props and event callbacks are in
the package README and in the `components` types. Do not guess a prop or
callback name.

## Read these, don't guess

The package README at `node_modules/@zitadel/sdk-remix/README.md` and the
`.d.ts` types under `dist/` (start at `dist/server.d.ts` for the middleware and
`dist/components.d.ts` for the components and hooks, `dist/client.d.ts` for the configuration, and follow their re-exports) are authoritative
and versioned with the installed package. Read them before wiring anything, and
let them override anything remembered. This skill teaches the pattern, not a
full catalog of options or the shared JWT-verification pipeline (that lives in
`@zitadel/sdk-core`). Check exact option names and defaults against the
installed version rather than assuming.

## Gotchas

- **Signing in and out from your own UI.** Call `signIn()` and `signOut()`, the plain functions the
  SDK exports beside its session read, from an event handler in the browser. They are not hooks. Do
  not build the login URL or call the sessions API by hand. The README has the options.
- **Reacting to a sign-in or sign-out.** Call `onSignedIn(callback)` and `onSignedOut(callback)`,
  the plain functions the SDK exports beside `signIn()` and `signOut()`, instead of watching the
  session in a hook. Each returns the function that stops listening. Neither is called for a page
  that loads already signed in or signed out. Register `onSignedIn` outside signed-out content, which the sign-in widget can remove before the call.
  The README has the details.
- **Never read the project secret in the browser.** It belongs in the server middleware only.
- **Import the components entry once.** A second import adds nothing, and a missing one leaves
  the elements unregistered.
- **Client address.** Remix gives middleware no client address, so the direct client IP joins
  `X-Forwarded-For` only when something installs `clientAddress` on the request context; otherwise
  the platform proxy's header is forwarded unchanged.
- **Keep the proxy path matching the middleware.** The middleware answers `/__nextgen` by default,
  so the elements must point at the same `proxyPath`.
- **Call `configureZitadel()` in the client entry.** Without it the widgets have no project to sign in to.
- **Callbacks need the browser.** A widget with a callback, `ZitadelSignedIn` and `ZitadelSignedOut` go
  inside a `clientEntry` component.
- **Do not put the middleware after a route that reads the session.** The route would see no
  verified session.
- **`useSession` and `useUser` take the handle.** Pass the component `handle` as the first argument,
  and call the hooks in the setup scope, not in the render function. They read in the browser only:
  on a server and during hydration they are `loading`, which is unknown, not signed out, so never
  redirect to sign-in on `error`.
- **Keep `.env.local` out of source control.** It holds the project secret.
