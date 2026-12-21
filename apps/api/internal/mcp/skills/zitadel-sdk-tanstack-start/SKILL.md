---
name: zitadel-sdk-tanstack-start
description: >-
  Integrate Zitadel authentication into an existing or custom TanStack Start app
  with @zitadel/sdk-tanstack-start. Use when the user wants login, logout,
  session handling, or protected routes in a TanStack Start (React) app —
  registering the request middleware in `src/start.ts`, guarding a route with a
  server function, or rendering the `ZitadelLogin` / `ZitadelSession` widgets.
---

# @zitadel/sdk-tanstack-start

TanStack Start request middleware and helpers that add Zitadel auth to
a TanStack Start app. The middleware proxies auth traffic same-origin under
`/__nextgen`, verifies the session JWT via JWKS on the server, places the result
on the request context as `zitadelAuth`, and redirects unauthenticated requests
on protected routes. It also ships the widgets (a `/components` entry), so one
package is enough.

## When to use

Use this skill to wire Zitadel sign-in into a TanStack Start app, new or existing, or to
change a wiring that is already there. It covers the app's code. The project,
its secret, the env files and the login configuration come from
`zitadel project create` and `zitadel deploy`: the `zitadel-add-login` skill
takes you through the whole job and sends you here for the TanStack Start part.

## Install

```bash
pnpm add @zitadel/sdk-tanstack-start@latest
```

Peer deps: `@tanstack/react-start >=1.168.10`, `react >=18`, `react-dom >=18`.

## Integrate

**1. Request middleware.** Register it in `src/start.ts`, the file TanStack Start
auto-loads, via `requestMiddleware`. Having this file turns off the automatic
CSRF protection for server functions, so list `createCsrfMiddleware` before auth.
When the app already has a `src/start.ts`, keep what it registers: add the two
middlewares to its `requestMiddleware` list (CSRF first, then auth, before the
app's own) rather than replacing the file:

```ts
import { createCsrfMiddleware, createMiddleware, createStart } from '@tanstack/react-start';
import { createZitadelRequestMiddleware } from '@zitadel/sdk-tanstack-start/server';

const csrfMiddleware = createCsrfMiddleware({
  filter: (ctx) => ctx.handlerType === 'serverFn',
});

const authMiddleware = createMiddleware({ type: 'request' }).server(
  createZitadelRequestMiddleware({
    url: process.env.ZITADEL_URL,
    projectSecret: process.env.ZITADEL_PROJECT_SECRET,
    protectedRoutes: ['/admin', '/dashboard*'], // trailing * matches sub-paths
    loginPath: '/login',
  }),
);

export const startInstance = createStart(() => ({
  requestMiddleware: [csrfMiddleware, authMiddleware],
}));
```

Sessions count only in the app's own project: `projectId`, else
`ZITADEL_PROJECT_ID`, else `VITE_ZITADEL_PROJECT_ID`. With none set, nobody is
signed in.

**Pin the dev port.** The project admits the origin the app is served from, so
run Vite with `--port 3000 --strictPort` (the port of the origin it was created
with) in the `dev` script. Without `--strictPort` Vite moves to the next free
port when that one is taken, and sign-in is refused there because that origin
is not admitted.

The same proxy/verify/protect decision is exported as the framework-agnostic
`handleZitadelRequest(request, options)` for a custom server entry.

**2. Read auth and guard routes through a server function.** Server functions
receive the middleware's context; a route's `beforeLoad` does not, and on
client-side navigation it runs in the browser. Call a server function from
`beforeLoad`:

```ts
import { createServerFn } from '@tanstack/react-start';
import { createFileRoute, redirect } from '@tanstack/react-router';
import { getAuth } from '@zitadel/sdk-tanstack-start/server';

// A server function's return value is serialised to the browser, so return
// only client-safe fields: `getAuth` also carries the raw session token.
const fetchAuth = createServerFn().handler(({ context }) => {
  const auth = getAuth(context);
  return auth.isAuthenticated
    ? { isAuthenticated: true as const, userId: auth.session.userId }
    : { isAuthenticated: false as const };
});

export const Route = createFileRoute('/admin')({
  beforeLoad: async ({ location }) => {
    const auth = await fetchAuth();
    if (!auth.isAuthenticated) throw redirect({ to: '/login', search: { next: location.publicHref } });
    return { userId: auth.userId };
  },
});
```

`ensureAuthenticated(context)` in a server function returns the signed-in state, so `session` needs no null check. A signed-out visitor is redirected with `303` to `loginPath` (default: the `loginPath` of the middleware, else `/login`) with the page in `next`. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId`, such as `ensureAuthenticated(context, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose` or `accountName` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. A session that cannot be judged yet answers `503` and never redirects. The `503` reaches the browser when a client calls the server function over HTTP. A server-rendered page can await the server function in `beforeLoad` or a loader. Then TanStack Router answers `500` for the thrown `Response`, and a hard load shows an error page instead of `503`. The visitor is still never redirected and never sees the page. `ensureUnauthenticated(context, { redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a sign-in pending through `auth_request` or `flow` stays. Keep `getAuth(context)` for reading the state without stopping the request.

**3. Render the widgets** from the `/components` entry, with `configureZitadel` from
`/client`:

```tsx
import { ZitadelLogin } from '@zitadel/sdk-tanstack-start/components';
import { configureZitadel } from '@zitadel/sdk-tanstack-start/client';

const project = configureZitadel({
  projectId: import.meta.env.VITE_ZITADEL_PROJECT_ID,
  proxyPath: '/__nextgen',
});

export function LoginPage() {
  return <ZitadelLogin project={project} purpose="login" postSignInUrl="/admin" />;
}
```

`<ZitadelSession project={project} postSignOutUrl="/login" />` renders the
signed-in card with sign-out, and `<ZitadelLogout>` a sign-out control on its own.

## Widget props and events

Its `/components` entry wraps the widgets from `@zitadel/sdk-react`, so one package is enough and nothing else is installed. Read the `@zitadel/sdk-react` skill for the widget props and events.

## Read these, don't guess

The package README at `node_modules/@zitadel/sdk-tanstack-start/README.md` and
the bundled `.d.ts` types (`dist/server.d.ts`, `dist/client.d.ts`,
`dist/components.d.ts`) are authoritative and versioned with the installed package —
read them before wiring anything, and let them override anything remembered.
This skill teaches the pattern, not a full catalog of options, widget props, or
the shared JWT-verification pipeline (that lives in `@zitadel/sdk-core`). Check
exact option names, props, and defaults against the installed version rather
than assuming.

## Gotchas

- **Signing in and out from your own UI.** Call `signIn()` and `signOut()`, the plain functions the
  SDK exports beside its session read, from an event handler in the browser. They are not hooks. Do
  not build the login URL or call the sessions API by hand. The README has the options.
- **Import widgets from `/components`, not `/client`.** `/client` only configures the
  SDK and exports no components.
- **The widgets render nothing on the server and during hydration.** They mount
  right after, with every prop in place; do not expect them in the SSR markup.
- **Keep `createCsrfMiddleware` ahead of auth.** `src/start.ts` opts the app out
  of TanStack Start's automatic CSRF protection.
- **`beforeLoad` has no `zitadelAuth`.** Read it with `getAuth(context)` inside a
  server function, not from the route context.
- **Never return `getAuth(context)` itself from a server function.** Its session
  carries the raw token, and a server function's result reaches browser scripts.
  Return only `userId` and other client-safe fields.
- **`protectedRoutes` only guards full document requests.** Client-side `<Link>`
  navigation needs the `beforeLoad` server-function guard; without it only the
  `ZitadelSession` card sends a signed-out visitor away.

- Reading who is signed in from components: `useSession` from
  `@zitadel/sdk-tanstack-start/components` (it takes no arguments). It reads in
  the browser only: on a server and during hydration it is `loading`, which is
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

- To show UI only to signed-in or only to signed-out visitors, use `ZitadelSignedIn` and `ZitadelSignedOut` from `@zitadel/sdk-tanstack-start/components`. They read the same session as `useSession`, and show neither on a server, while loading or when the first read failed. They are for display only, not access control: never put private data inside them. Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.

- Reading only the signed-in user from components: `useUser` from
  `@zitadel/sdk-tanstack-start/components` (it takes no arguments). It is the
  user view of the session: it shares the read of `useSession`, loads the same
  way and never carries a token. The README has the result fields and the
  statuses.