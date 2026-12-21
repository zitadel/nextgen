---
name: zitadel-sdk-next
description: >-
  Integrate Zitadel authentication into a Next.js App Router app with
  @zitadel/sdk-next. Use whenever the user wants to add Zitadel login,
  registration, logout, or session handling to a Next.js project — wiring the
  auth middleware/proxy, reading sessions in Server or Client Components,
  rendering the `<zitadel-login>` UI, or customizing an existing Zitadel + Next
  integration.
---

# @zitadel/sdk-next

Next.js middleware and helpers that wire the Zitadel auth UI and session
verification into an App Router app.

## When to use

Use this skill to wire Zitadel sign-in into a Next.js app, new or existing, or to
change a wiring that is already there. It covers the app's code. The project,
its secret, the env files and the login configuration come from
`zitadel project create` and `zitadel deploy`: the `zitadel-add-login` skill
takes you through the whole job and sends you here for the Next.js part.

## Install

```bash
pnpm add @zitadel/sdk-next@latest
```

Peer deps the package expects: `next >=15.2.3`, `react >=18`, `react-dom >=18`.
TypeScript `>=5.0` (the SDK consumer floor; the package is built against a
newer TypeScript, but that does not raise the floor for your project).

## Integrate

The package has per-runtime entry points — import from the one that matches
where the code runs, not the root, from client modules:

| Import                         | Runs in                           | Provides                           |
| ------------------------------ | --------------------------------- | ---------------------------------- |
| `@zitadel/sdk-next/middleware` | Edge middleware                   | `zitadelMiddleware`, `createProxy` |
| `@zitadel/sdk-next/server`     | Server Components, Route Handlers | `getAuth()`, `ensureAuthenticated()`, `ensureUnauthenticated()`, `ZitadelProvider` |
| `@zitadel/sdk-next/react`      | Client Components                 | `useAuth()`, `AuthContextProvider` |
| `@zitadel/sdk-next/session`    | Client Components                 | client-safe session types          |
| `@zitadel/sdk-next/client`     | Client boundary                   | `configureZitadel()`, web components |
| `@zitadel/sdk-next/components` | Client Components                 | `ZitadelLogin`, `ZitadelLogout`, `ZitadelSession` |

**1. Request-boundary proxy.** It proxies `/__nextgen/*` to the auth backend
(same-origin), verifies the session JWT via JWKS, and redirects unauthenticated
users on protected routes. **The filename and exported function depend on the
Next.js major version** — `proxy.ts`/`proxy` is Next 16+, while Next 15 uses the
request middleware:

- **Next 16+:** create `proxy.ts` exporting `proxy`.
- **Next 15:** create `middleware.ts` exporting `middleware`.

**The file must sit beside the `app` directory:** at the project root for
`app/` (the `create-next-app` default), in `src/` only for `src/app/`. Next.js
ignores the file anywhere else without a warning: protected pages answer
signed out and `/__nextgen/*` answers 404.

The body is the same either way (only the file and function name change):

```ts
// Next 16+: proxy.ts beside app/, exporting `proxy`.
// Next 15:  middleware.ts beside app/, exporting `middleware` (rename the function).
import { zitadelMiddleware } from '@zitadel/sdk-next/middleware';
import type { NextRequest } from 'next/server';

export function proxy(req: NextRequest) {
  return zitadelMiddleware(req, {
    url: process.env.ZITADEL_URL,
    protectedRoutes: ['/admin', '/dashboard*'],
    loginPath: '/login',
  });
}

// Every route but Next.js's build files: protectedRoutes alone decides what
// needs a sign-in. A protected route a narrower matcher leaves out stays public.
export const config = { matcher: ['/((?!_next/static|_next/image|favicon.ico).*)'] };
```

When unsure which one the app runs, read the `next` version in its
`package.json` (or `node_modules/next/package.json`): 16 and later take
`proxy.ts`, 15 takes `middleware.ts`. Keep only one of the two files.

**2. Read the session server-side** with `getAuth()` (it re-verifies the tunnelled
token — the header alone is never trusted):

```tsx
import { getAuth } from '@zitadel/sdk-next/server';

// Render <Greeting /> inside <Suspense>: with Cache Components on (the
// create-next-app default), Next.js refuses request data outside it.
async function Greeting() {
  const session = await getAuth();
  if (!session.isAuthenticated) return <p>Not signed in</p>;
  return <p>Hello {session.session.display ?? session.session.userId}</p>;
}
```

To guard a page, call `ensureAuthenticated()` instead. It returns the signed-in state, so `session` needs no null check. A signed-out visitor goes to `loginPath` (default: the `loginPath` of the middleware, else `/login`) with the page in `next`. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId`, such as `await ensureAuthenticated({ accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose` or `accountName` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. A session that cannot be judged yet never redirects and throws `E_ZITADEL_ENSURE_SESSION_UNKNOWN`, because Next.js cannot answer `503` from a page. `ensureUnauthenticated({ redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a sign-in pending through `auth_request` or `flow` stays. Both take only options and are awaited. The middleware `matcher` must cover the guarded route, because the guard reads the visited URL from `x-zitadel-request-url`.

**3. Seed client components** by rendering `ZitadelProvider` (server-only — it
strips the raw token before the server→client boundary) in your root layout,
then read with `useAuth()` in any client component. It takes the `getAuth()`
result as `session`, read inside `<Suspense>` so prerendering does not fail:

```tsx
// app/layout.tsx
import { getAuth, ZitadelProvider } from '@zitadel/sdk-next/server';
import { Suspense, type ReactNode } from 'react';

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html>
      <body>
        <Suspense>
          <AuthProvider>{children}</AuthProvider>
        </Suspense>
      </body>
    </html>
  );
}

async function AuthProvider({ children }: { children: ReactNode }) {
  const session = await getAuth();
  return <ZitadelProvider session={session}>{children}</ZitadelProvider>;
}
```

For chrome on pages the
matcher does not cover, read client-side with `useSession()` from
`@zitadel/sdk-next/components` instead — it fetches same-origin
`{proxyPath}/api/v1/projects/{projectId}/sessions/me`.

**4. Login page.** Render `ZitadelLogin` from `@zitadel/sdk-next/components`
client-side only (via `next/dynamic` with `ssr: false`); call
`configureZitadel({ projectId, proxyPath })` from the same entry inside the
dynamic import, and set the `postSignInUrl` prop. `ZitadelLogout` and
`ZitadelSession` exist for logout and profile UI. Sign-in/out navigate to `post-sign-in-url` /
`post-sign-out-url`, so chrome re-reads on the next page load.

**5. Pin the dev port.** The project admits the origin the app is served
from, so run `next dev --port 3000` (the port of the origin it was created
with) in the `dev` script. Without it Next.js moves to the next free port when
3000 is taken, and sign-in is refused there because that origin is not
admitted.

## Widget props and events

`ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` from `@zitadel/sdk-next/components` are the `@zitadel/sdk-react` wrappers, so they take the same camelCase props, which the `@zitadel/sdk-react` skill lists. They set object props such as `project` and `locales` as element properties on React 18 and 19, through server-rendered hydration too. The table below lists the events and their callbacks.

Each widget event reaches the callback in the last column, which receives the event's `detail` payload.

| Widget event | Fires when | Detail | Widgets | Callback |
| --- | --- | --- | --- | --- |
| `zitadel-flow-step` | Login shows a step, the first one included. | `{ step }` | Login | `onFlowStep` |
| `zitadel-flow-input` | The visitor edits a field. | `{ name, value }` | Login | `onFlowInput` |
| `zitadel-flow-complete` | The flow reaches a terminal step. | `{ behavior, redirect_uri?, handoff_token?, handoff_token_expires_at? }` | Login | `onFlowComplete` |
| `zitadel-flow-redirect` | The widget hands the browser to an identity provider; nobody is signed in yet. | `{ redirect_url, step }` | Login | `onFlowRedirect` |
| `zitadel-flow-error` | The flow reports an error. | `{ message }` | Login | `onFlowError` |
| `zitadel-signout` | The user signs out. | `{ display, identifier }` | Logout, Session | `onSignout` |

```tsx
<ZitadelLogin project={project} theme="light" onFlowComplete={(detail) => track(detail)} />
```

## Read these, don't guess

This skill is the **pattern**, not an API catalog — it deliberately omits exact
prop/option names so it does not drift with the package version. For the
authoritative, version-correct specifics:

- `node_modules/@zitadel/sdk-next/README.md` — the full setup walkthrough with
  every code sample.
- The package's TypeScript types (`.d.ts` per entry point) — exact exported
  names, component props, `configureZitadel()` config, and the full middleware
  options table (`proxyPath`, `ignoredRoutes`, `audience`, `allowedAlgorithms`,
  timeouts, …).

Confirm names against those before writing code.

## Gotchas

- **Signing in and out from your own UI.** Call `signIn()` and `signOut()`, the plain functions the
  SDK exports beside its session read, from an event handler in the browser. They are not hooks. Do
  not build the login URL or call the sessions API by hand. The README has the options.
- **Never import the package root from a `"use client"` module.** The root
  re-exports the server-only `getAuth()`; pulling it into a client graph fails the
  build. Client code imports `useSession` and `sessionStore` from `/components`, `useAuth` and `AuthContextProvider` from `/react`, and client types from `/session`.
- **`ZitadelProvider` is server-only** and must not be re-exported through a
  `"use client"` `providers.tsx` wrapper — that would leak the unstripped token
  into the RSC flight payload. To seed from client state, use
  `AuthContextProvider` from `/react` (typed as the token-less shape; it strips nothing).
- **Same-origin proxy is required.** The widgets and `useSession()` hit
  `{proxyPath}/api/v1/projects/{projectId}/sessions/me` on the same origin; the middleware `matcher` must
  cover `{proxyPath}/:path*` or the proxy breaks.
- **A protected route must be in the matcher too.** Next.js runs the
  middleware only on routes the matcher covers, so a `protectedRoutes` entry a
  narrower matcher misses is never redirected. Keep the every-route matcher.
- **`getAuth()` only sees a session on routes the matcher covers.** A header on an
  unmatched public page always looks signed out — use `useSession()` there.
- **`useSession()` reads no environment variable.** It reads the project of
  `configureZitadel()` only, so pass `NEXT_PUBLIC_ZITADEL_PROJECT_ID` to it in a
  client module; without that call the hook answers `error` with `session.no_project`.
- **`useSession()` status `error` means *unknown*, not signed out** (broken proxy /
  network / 5xx). Render a neutral or error state, never the signed-out CTA.
- **Config handles:** `ZITADEL_URL` (backend, server-side),
  `ZITADEL_PROJECT_ID` (server-side) and `NEXT_PUBLIC_ZITADEL_PROJECT_ID`
  (passed to `configureZitadel`). If the middleware runs with custom
  verification options, pass the same ones to `getAuth()` so both layers accept
  the same tokens.
- **Sessions count only in the app's own project:** `projectId`, else
  `ZITADEL_PROJECT_ID`, else `NEXT_PUBLIC_ZITADEL_PROJECT_ID`. With none set,
  nobody is signed in. A session of another project on the same host reads as
  signed out.

- Reading who is signed in from components: `useSession` from
  `@zitadel/sdk-next/components` (it takes no arguments). It reads in the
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

- To show UI only to signed-in or only to signed-out visitors, use `ZitadelSignedIn` and `ZitadelSignedOut` from `@zitadel/sdk-next/components`. They read the same session as `useSession`, and show neither on a server, while loading or when the first read failed. They are for display only, not access control: never put private data inside them. Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.

- Reading only the signed-in user from components: `useUser` from
  `@zitadel/sdk-next/components` (it takes no arguments). It is the user view of
  the session: it shares the read of `useSession`, loads the same way and never
  carries a token. The README has the result fields and the statuses.