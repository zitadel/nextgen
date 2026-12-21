---
name: zitadel-sdk-solid-start
description: >-
  Integrate Zitadel authentication into an existing or custom SolidStart app
  with @zitadel/sdk-solid-start. Use when the user wants login, logout, session
  handling, or protected routes in a SolidStart 2 app — registering the
  middleware, reading auth state in a server function, or rendering the
  `ZitadelLogin` / `ZitadelSession` widgets.
---

# @zitadel/sdk-solid-start

SolidStart middleware and helpers that add Zitadel auth to a
SolidStart app. The middleware proxies auth traffic same-origin under
`/__nextgen`, verifies the session JWT via JWKS on the server, writes the result
to `event.locals.zitadelAuth`, and redirects unauthenticated requests on
protected routes. It also re-exports the widgets from `/components`, so one
package is enough.

## When to use

Use this skill to wire Zitadel sign-in into a SolidStart app, new or existing, or to
change a wiring that is already there. It covers the app's code. The project,
its secret, the env files and the login configuration come from
`zitadel project create` and `zitadel deploy`: the `zitadel-add-login` skill
takes you through the whole job and sends you here for the SolidStart part.

It needs SolidStart 2: a SolidStart 1 app must upgrade first.

## Install

```bash
pnpm add @zitadel/sdk-solid-start@latest @zitadel/sdk-solid@latest
```

The widgets come from `@zitadel/sdk-solid`, which `@zitadel/sdk-solid-start/components`
re-exports; it must be in the app's own `package.json` too, or the Solid Vite
plugin does not compile it. Peer deps: `@solidjs/start ^2.0.0`, `solid-js ^1.8.0`.

The project admits the app by its origin, so run the dev server on that port
and keep it there: add `--strictPort` to the `dev` script (`vite dev --port 5173
--strictPort`), or a server that finds the port taken moves to another one,
whose origin sign-in refuses.

## Integrate

**1. Middleware.** Create `src/middleware.ts`, wrapped in SolidStart's
`createMiddleware`, and register it with the `solidStart()` Vite plugin:

```ts
// src/middleware.ts
import { createMiddleware } from '@solidjs/start/middleware';
import { createZitadelMiddleware } from '@zitadel/sdk-solid-start/server';

export default createMiddleware(
  createZitadelMiddleware({
    protectedRoutes: ['/admin', '/dashboard*'], // trailing * matches sub-paths
    loginPath: '/login',
  }),
);
```

```ts
// vite.config.ts
import { defineConfig } from 'vite';
import { solidStart } from '@solidjs/start/config';
import { nitro } from 'nitro/vite';

export default defineConfig({
  plugins: [solidStart({ middleware: './src/middleware.ts' }), nitro()],
});
```

`url` and `projectSecret` default to `ZITADEL_URL` and `ZITADEL_PROJECT_SECRET`
from the server environment; pass them only to override. Sessions count only in
the app's own project: `projectId`, else `ZITADEL_PROJECT_ID`, else
`VITE_ZITADEL_PROJECT_ID`. With none set, nobody is signed in. To compose with your own
handlers, spread the config's `onRequest` into your own `createMiddleware` call.

**2. Read auth server-side** with `getAuth(getRequestEvent()!)` inside a
`'use server'` function:

```ts
import { getRequestEvent } from 'solid-js/web';
import { getAuth } from '@zitadel/sdk-solid-start/server';

export function requireUser() {
  'use server';
  const auth = getAuth(getRequestEvent()!);
  if (!auth.isAuthenticated) throw new Error('Unauthorized');
  return auth.session.userId;
}
```

`protectedRoutes` only guards full page loads. To keep a route from rendering at
all without a session, check the session in a `query` that calls
`ensureAuthenticated(getRequestEvent()!)` and call it from the route's `preload` — it
runs on the server for client-side navigation too. `ensureAuthenticated` returns the
signed-in state, so `session` needs no null check. A signed-out visitor goes to
`loginPath` (default: the `loginPath` of the middleware, else `/login`) with the page in `next`. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId`, such as `ensureAuthenticated(getRequestEvent()!, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose` or `accountName` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. A session that cannot be
judged yet answers `503` and never redirects. `ensureUnauthenticated(getRequestEvent()!, { redirectTo })`
is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`),
and a sign-in pending through `auth_request` or `flow` stays.
A plain API route (`src/routes/x.ts`) is not covered: SolidStart's server turns any thrown
non-`Error` value into a `500`, so a thrown redirect or `503` is never sent. In an API route, read
`getAuth` and answer with a returned `Response` yourself.

**3. Render the widgets** from `@zitadel/sdk-solid-start/components`, loaded with SolidStart's
`clientOnly` so they are created in the browser and the package stays out of the
server render:

```tsx
import { clientOnly } from '@solidjs/start';

const ZitadelLogin = clientOnly(() =>
  import('@zitadel/sdk-solid-start/components').then((m) => ({ default: m.ZitadelLogin })),
);

export default function Login() {
  return (
    <ZitadelLogin
      projectId={import.meta.env.VITE_ZITADEL_PROJECT_ID}
      proxyPath="/__nextgen"
      purpose="login"
      postSignInUrl="/admin"
    />
  );
}
```

`ZitadelSession` (with `postSignOutUrl="/login"`) and `ZitadelLogout` load the
same way.

## Widget props and events

`ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` from `@zitadel/sdk-solid-start/components` are the `@zitadel/sdk-solid` widgets, so read its skill for the widget props and events.

## Read these, don't guess

The package README at `node_modules/@zitadel/sdk-solid-start/README.md` and the
`.d.ts` types under `dist/` (start at `dist/server.d.ts` and `dist/client.d.ts`
and follow their re-exports) are authoritative and versioned with the installed
package — read them before wiring anything, and let them override anything
remembered. This skill teaches the pattern, not a
full catalog of options or the shared JWT-verification pipeline (that lives in
`@zitadel/sdk-core`). For widget props and callbacks, read
`node_modules/@zitadel/sdk-solid/README.md` and its types. Check exact option
names and defaults against the installed version rather than assuming.

## Gotchas

- **Signing in and out from your own UI.** Call `signIn()` and `signOut()`, the plain functions the
  SDK exports beside its session read, from an event handler in the browser. They are not hooks. Do
  not build the login URL or call the sessions API by hand. The README has the options.
- **Wrap the config in `createMiddleware`.** SolidStart 2 registers the default
  export as an array of h3 middleware; exporting the bare
  `createZitadelMiddleware(...)` object registers nothing and `/__nextgen/*`
  404s.
- **Pass `projectId` / `proxyPath` as props, not a `configureZitadel` handle.**
  Building the handle imports the `/components` entry at module scope, outside
  the `clientOnly` boundary.
- **Import `/components` only through `clientOnly`.** The entry registers custom
  elements on import, so never import it at module scope in a server-rendered file.
- **Client-side navigation skips the middleware.** Without a preloaded server
  query, only the `ZitadelSession` card sends a signed-out visitor away.

- Reading who is signed in from components: `useSession` from
  `@zitadel/sdk-solid-start/components` (it takes no arguments). It needs the
  project from `configureZitadel()`, which the widget routes never call: call
  `configureZitadel({ projectId: import.meta.env.VITE_ZITADEL_PROJECT_ID ?? "",
  proxyPath: "/__nextgen" })` from `@zitadel/sdk-solid-start/client` at the top
  of `src/entry-client.tsx`, and load the component that calls the hook with
  `clientOnly`, like the widgets. It reads in the
  browser only: on a server and during hydration it is `loading`, which is
  unknown, not signed out, and its `error` status means no answer yet, so never
  redirect to sign-in on `error` and keep no auth state of your own. A sign-out
  in place updates every component by itself: the hook shares the session with `signOut()` and the stock session and logout
  components, so it shows their sign-out without another read. It does not read again on the flow-complete event,
  which fires before the sign-in is exchanged for the session cookie; an app
  that completes a sign-in in place and exchanges the handoff itself calls
  `refresh` once its exchange is done. It reads the project that
  `configureZitadel()` set up in this browser page. A mounted hook also reads
  again when `configureZitadel()` stores a configuration for the first time. The
  README has the result fields and the statuses.

- To show UI only to signed-in or only to signed-out visitors, use `ZitadelSignedIn` and `ZitadelSignedOut` from `@zitadel/sdk-solid-start/components`. They read the same session as `useSession`, and show neither on a server, while loading or when the first read failed. They are for display only, not access control: never put private data inside them. Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.

- Reading only the signed-in user from components: `useUser` from
  `@zitadel/sdk-solid-start/components` (it takes no arguments). It is the user
  view of the session: it shares the read of `useSession`, loads the same way
  and never carries a token. The README has the result fields and the statuses.