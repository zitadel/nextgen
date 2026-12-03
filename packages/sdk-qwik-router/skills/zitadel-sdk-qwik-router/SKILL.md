---
name: zitadel-sdk-qwik-router
description: >-
  Integrate Zitadel authentication into an existing or custom Qwik Router app with
  @zitadel/sdk-qwik-router. Use when the user wants login, logout, session
  handling, or protected routes in a Qwik 2 (Qwik Router) app and is wiring the
  SDK by hand rather than letting the CLI scaffold a fresh project — adding the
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

The `zitadel` CLI (`zitadel setup --framework qwik-router`) scaffolds the handler
plugin, login/register/profile routes, and `.env.local` into a fresh or detected
Qwik Router project — prefer it for greenfield work. Reach for **this skill** when
you are adding auth to an **existing or custom** Qwik Router app by hand, or
adjusting a scaffolded wiring.

## Install

```bash
pnpm add -D @zitadel/sdk-qwik-router@latest
```

Install both as **dev dependencies**: Qwik bundles `devDependencies` into the
server build and leaves `dependencies` external. Peer deps: `@qwik.dev/core` and
`@qwik.dev/router`, both `^2.0.0-beta.45`. A Qwik 1 app (`@builder.io/qwik-city`)
must migrate to `@qwik.dev/*` first.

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
import { getAuth } from '@zitadel/sdk-qwik-router/server';

export const useUser = routeLoader$((ev) => {
  const auth = getAuth(ev);
  if (!auth.isAuthenticated) throw ev.redirect(302, '/login');
  return { userId: auth.session.userId };
});
```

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
  in place updates every component by itself: the stock session and logout
  components fire their sign-out event after the server cleared the session, and
  the hook reads again on it. It does not read again on the flow-complete event,
  which fires before the sign-in is exchanged for the session cookie; an app
  that completes a sign-in in place and exchanges the handoff itself calls
  `refresh` once its exchange is done. It reads the project that
  `configureZitadel()` set up in this browser page; in Qwik Router, call
  `configureZitadel()` in a module the browser loads before the hook first
  reads, such as the root component's module, because a route's
  `configureZitadel()` call does not run in the browser. A mounted hook also reads again when `configureZitadel()`
  stores a configuration for the first time. The README has the result fields
  and the statuses.

- Reading only the signed-in user from components: `useUser` from
  `@zitadel/sdk-qwik-router/components` (it takes no arguments). It is the user
  view of the session: it shares the read of `useSession`, loads the same way
  and never carries a token. The README has the result fields and the statuses.