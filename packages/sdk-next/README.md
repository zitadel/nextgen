# @zitadel/sdk-next

Next.js middleware, helpers and components for Zitadel.

## Installation

```bash
pnpm add @zitadel/sdk-next@latest
```

Requires Next.js 15.2.3 or later. Earlier 15.x releases skip middleware for a
request that sends an `x-middleware-subrequest` header (CVE-2025-29927), which
on self-hosted deployments would let any request past `protectedRoutes`.

## Requirements

Peer dependencies: `next >=15.2.3`, `react >=18` and `react-dom >=18`.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Entry points

| Import                         | Runs in                          | Provides                                         |
| ------------------------------ | -------------------------------- | ------------------------------------------------ |
| `@zitadel/sdk-next/middleware` | Edge middleware                  | `zitadelMiddleware`, `createProxy`               |
| `@zitadel/sdk-next/server`     | Server Components, Route Handlers | `auth()`, `ZitadelProvider`                      |
| `@zitadel/sdk-next/react`      | Client Components                | `useAuth()`, `AuthContextProvider`               |
| `@zitadel/sdk-next/session`    | Client Components                | `getSession()`                                   |
| `@zitadel/sdk-next/client`     | Client boundary                  | Web-component registration, `configureZitadel()` |
| `@zitadel/sdk-next/components` | Client Components                | `ZitadelLogin`, `ZitadelLogout`, `ZitadelSession` |

The package root re-exports the server and client surfaces together for use
in server modules. Do not import the root from a `"use client"` module: it
pulls in the server-only `auth()`, which fails the build with an import trace
(exactly how depends on the bundler's tree shaking — the supported client
imports are `/react` and `/session`). `ZitadelProvider` is itself server-only
because it accepts the token-bearing `auth()` result — see section 3.

## Setup

### 1. Middleware

Create `proxy.ts` next to your `app` directory (at the project root, or in
`src/` when you use `src/app`). On Next.js 15, name the file `middleware.ts`
and the function `middleware`:

```ts
import { zitadelMiddleware } from '@zitadel/sdk-next/middleware';
import type { NextRequest } from 'next/server';

export function proxy(req: NextRequest) {
  return zitadelMiddleware(req, {
    url: process.env.ZITADEL_URL,
    protectedRoutes: ['/admin', '/dashboard*'],
    loginPath: '/login',
  });
}

export const config = {
  matcher: ['/((?!_next/static|_next/image|favicon.ico).*)'],
};
```

This `matcher` covers every route but Next.js's build files, so
`protectedRoutes` alone decides which routes need a sign-in. Next.js runs the
middleware only on the routes its `matcher` covers: a protected route that a
narrower `matcher` leaves out is never redirected, and stays public.

The middleware runs on every matched route and does three things in one pass:

1. **Proxies** `/__nextgen/*` requests to the auth backend
2. **Checks** the session on protected routes: an opaque session token against the backend's `GET /sessions/me`, a JWT via JWKS using the Web Crypto API. On other routes it checks only a JWT, which takes no call to the backend, and hands an opaque token to `auth()`, so a page that never reads the session costs no call
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `<zitadel-login>` returns after sign-in

### 2. Reading auth in a Server Component

```tsx
import { auth } from "@zitadel/sdk-next/server";
import { Suspense } from "react";

export default function Page() {
  return (
    <Suspense fallback={<p>Loading…</p>}>
      <Greeting />
    </Suspense>
  );
}

async function Greeting() {
  const session = await auth();
  if (!session.isAuthenticated) return <p>Not signed in</p>;
  return <p>Hello {session.session.display ?? session.session.identifier}</p>;
}
```

`auth()` reads the request, so whatever awaits it renders inside
`<Suspense>`: with Cache Components on (`cacheComponents`, which
`create-next-app` enables), Next.js refuses request data outside it.

`auth()` reads the token the middleware tunnelled into the request headers
and **verifies it before trusting it** — JWTs cryptographically via JWKS,
opaque tokens against the backend's `GET /sessions/me` (which also supplies
the user's identity). A forged `x-zitadel-auth-token` header sent directly by
a client to a route outside the middleware `matcher` is rejected. Two things
follow:

- `auth()` only reports a session on routes the `matcher` covers — on other
  routes the token never reaches it (see section 4 for chrome on public
  pages).
- If the middleware runs with custom verification options (`audience`,
  `allowedAlgorithms`, …), pass the same values to `auth()` so both layers
  accept the same tokens.

`session.token` is the raw session token, available server-side for calling
upstream APIs. Never forward it into client components yourself —
`ZitadelProvider` strips it for you (next section).

### 3. Reading auth in a Client Component

Seed the client tree once in your root layout (a Server Component), then
read the state with `useAuth()` anywhere below it:

```tsx
import { auth, ZitadelProvider } from '@zitadel/sdk-next/server';
import { Suspense } from 'react';

export default function RootLayout({ children }) {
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

async function AuthProvider({ children }) {
  const session = await auth();
  return <ZitadelProvider session={session}>{children}</ZitadelProvider>;
}
```

`ZitadelProvider` converts the `auth()` result to the client-safe shape
**before** it crosses the server→client boundary: client components receive
`userId`, `identifier`, `identifierProperty` and `display`, and the raw session
token never enters the RSC flight payload, where any script on the page could
read it.

That strip only protects you while it runs on the server, which is why
`ZitadelProvider` is server-only and **must not be re-exported through a
`"use client"` wrapper** (the common `providers.tsx` pattern): the wrapper
would become the client boundary, and its still-unstripped `session` prop —
token included — would serialise into the flight payload before the provider
ever ran. The `server-only` guard turns that wrapper into a build error
instead of a silent leak. To seed the context from client-side state (e.g. a
`getSession()` read), render `AuthContextProvider` from
`@zitadel/sdk-next/react` — it is typed as the token-less
`ZitadelClientAuthResult`, and it does not strip anything, so pass it a value that
already has no token.

Then in any client component:

```tsx
'use client';
import { useAuth } from '@zitadel/sdk-next/react';

export function UserBadge() {
  const auth = useAuth();
  return <span>{auth.isAuthenticated ? (auth.session.display ?? auth.session.identifier) : 'Guest'}</span>;
}
```

`useAuth()` returns the same client-safe `ZitadelClientAuthResult` shape as
`getSession()` and sdk-nuxt's `useAuth()`. It reflects what the server knew
when the page rendered — which, like `auth()`, is only a live session on
routes the middleware `matcher` covers.

### 4. Session state for your own UI (any page)

`auth()` only sees a session on routes the middleware `matcher` covers, so with
a `matcher` that lists routes, a header on a public page would always look
signed out. For your app's own chrome in client components (header navigation,
account menus), read the session client-side with `getSession()` from
`@zitadel/sdk-next/session`. It fetches the same-origin
`{proxyPath}/api/v1/sessions/me?project_id=…` — the same read the `<zitadel-session>`
card performs — so it works on every page and the answer is the server's. The
project is the `projectId` option, else the project of `configureZitadel()`,
else `NEXT_PUBLIC_ZITADEL_PROJECT_ID`; with none, it reads as signed out:

```tsx
'use client';
import { useEffect, useState } from 'react';
import { getSession, type ZitadelClientAuthResult } from '@zitadel/sdk-next/session';

export function HeaderNav() {
  // undefined = not yet known — render neutral chrome, not "Sign in".
  const [auth, setAuth] = useState<ZitadelClientAuthResult>();
  const [error, setError] = useState<Error>();
  useEffect(() => {
    getSession({ projectId: process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID }).then(setAuth, setError);
  }, []);
  if (error) return <span role="alert">Session unavailable</span>;
  if (!auth) return null;
  return auth.isAuthenticated ? (
    <a href="/profile">{auth.session.display ?? auth.session.identifier ?? 'Account'}</a>
  ) : (
    <a href="/login">Sign in</a>
  );
}
```

A rejected `getSession()` means the state is *unknown* (broken proxy, network,
5xx) — render a neutral or error state, never the signed-out CTAs.

A `200` with a non-empty `user_id` resolves to
`{ isAuthenticated: true, session: { userId, identifier, identifierProperty, display } }`
(client-safe —
no token); the canonical `401/auth.unauthorized`, `403/sess.project_mismatch`
(a session of another project on the same host), `404/sess.not_found`, and
anonymous sessions resolve to signed out. The request
and response are both marked no-store. Any other response — including malformed
JSON or a framework's HTML 404 page from a misrouted proxy — throws so a broken
proxy doesn't silently render as signed out. Sign-in and sign-out navigate
(`post-sign-in-url` / `post-sign-out-url`), so chrome re-reads on the next page
load without extra wiring. For a hook that shares one read across components, reports
`loading` and `error` and updates in place, use `useSession` from
`@zitadel/sdk-next/components`; see [Reading the session in components](#reading-the-session-in-components).

### 5. Login page

The `ZitadelLogin` component (the `@zitadel/sdk-react` wrapper, re-exported from `@zitadel/sdk-next/components`) must be rendered client-side only. Split it into a server wrapper and a client widget:

```tsx
// app/login/page.tsx (server)
import { auth } from '@zitadel/sdk-next/server';
import { redirect } from 'next/navigation';
import { Suspense } from 'react';
import { LoginWidget } from './widget';

export default function LoginPage() {
  return (
    <Suspense>
      <SignedOutOnly />
    </Suspense>
  );
}

async function SignedOutOnly() {
  const session = await auth();
  if (session.isAuthenticated) redirect('/admin');
  return <LoginWidget />;
}
```

```tsx
// app/login/widget.tsx (client)
'use client';
import dynamic from 'next/dynamic';

const ZitadelLogin = dynamic(
  async () => {
    // The /components entry registers the custom elements AND re-exports
    // configureZitadel, so an app that only declares @zitadel/sdk-next
    // resolves everything it needs (strict package managers would not
    // resolve @zitadel/api or @zitadel/components transitively).
    const { ZitadelLogin: Login, configureZitadel } = await import(
      '@zitadel/sdk-next/components'
    );
    const project = configureZitadel({
      projectId: process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID!,
      proxyPath: '/__nextgen',
    });
    return function ZitadelLoginElement() {
      return <Login project={project} postSignInUrl="/admin" />;
    };
  },
  { ssr: false },
);

export function LoginWidget() {
  return <ZitadelLogin />;
}
```

There is no `api-base` prop — pass the handle returned by `configureZitadel()`
as `project`.

## Widget events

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

## Middleware options

An empty `url` or `projectSecret`, whether in the options or in the environment, counts as unset and falls back to the next source and then to the default (`http://localhost:8080` for `url`). `projectSecret` is a plain option of every server SDK. A route in `protectedRoutes` matches the raw path and the percent-decoded path, so `/%61dmin` is protected like `/admin`.

| Option              | Type                 | Default                  | Description                                                                                                                |
| ------------------- | -------------------- | ------------------------ | -------------------------------------------------------------------------------------------------------------------------- |
| `url`                 | `string`             | `ZITADEL_URL` env        | Full URL of the Zitadel auth backend. A trailing slash is ignored.                                                         |
| `projectId`         | `string`             | `ZITADEL_PROJECT_ID`, else `NEXT_PUBLIC_ZITADEL_PROJECT_ID` | The project this app signs its users in to. A session of any other project on the server reads as signed out and keeps its cookie; with no project, no session counts. Pass the same value to `auth()` |
| `proxyPath`         | `string`             | `"/__nextgen"`           | Path prefix proxied to the auth backend. Sign-in with an external provider currently requires the default: the provider returns to `/__nextgen/idp/{slug}/callback` |
| `protectedRoutes`   | `string[]`           | `[]`                     | Paths requiring a valid session. Trailing `*` matches sub-paths                                                            |
| `ignoredRoutes`     | `string[]`           | `[]`                     | Paths skipped entirely — no JWT check, no tunnelling. Useful for webhooks or health checks. Trailing `*` matches sub-paths |
| `loginPath`         | `string`             | `"/login"`               | Where to redirect unauthenticated users                                                                                    |
| `allowedAlgorithms` | `string[]`           | `["RS256", "ES256"]`     | JWT `alg` values to accept. Tokens with any other algorithm are rejected before JWKS is fetched                            |
| `allowedTokenTypes` | `string[]`           | `["JWT", "at+JWT"]`      | Accepted `typ` header values (case-insensitive). Set to `[]` to disable this check                                         |
| `clockSkewMs`       | `number`             | `5000`                   | Clock skew tolerance in ms for `exp`, `nbf`, `iat`                                                                         |
| `jwksTimeoutMs`     | `number`             | `5000`                   | Timeout in ms for JWKS endpoint requests. Token is rejected if the fetch exceeds this window                               |
| `opaqueTokenTimeoutMs` | `number`          | `5000`                   | Timeout in ms for opaque (non-JWT) session validation via `GET /sessions/me`. Also accepted by `auth()`                    |
| `proxyTimeoutMs`    | `number`             | `5000`                   | Timeout in ms for upstream proxy requests; requests exceeding it abort with a network error                                |
| `jwtKey`            | `string`             | unset                    | Reserved for future use — local PEM public key for offline JWT verification                                                |
| `audience`          | `string \| string[]` | not validated            | Expected `aud` claim value(s). When omitted, audience is not checked                                                       |

A signed-out request for a protected route is redirected with an absolute URL on the origin of the request, such as `https://app.example.com/login?next=%2Fadmin`, because `NextResponse.redirect` needs an absolute URL. The proxy forwards a client's `x-forwarded-host` and `x-forwarded-proto` unchanged and sets them from the request only when the client sent none. It cannot tell a trusted CDN or load balancer from a client, and the server builds the OAuth issuer and the `Secure` decision for session cookies from those headers, so strip them at the edge when clients can reach the app directly.

## How JWT verification works

The verification pipeline is shared across SDKs and documented once in
[`@zitadel/sdk-core`](https://github.com/zitadel/nextgen/tree/main/packages/sdk-core#how-jwt-verification-works).
On top of that pipeline, the Next.js middleware adds:

1. A request that carries an `x-zitadel-auth-token` header is refused with a 400 on every route, including ignored routes and the proxy path: the header is an internal channel that only the middleware writes, so a client never sends it
2. `auth()` re-applies the same verification to the tunnelled token in the server runtime — the header alone is never treated as proof of a session

## Testing

To test an app that uses this SDK end to end, against a real local Zitadel server, use [`@zitadel/testing`](https://github.com/zitadel/nextgen/tree/main/packages/testing#readme) ([guide](https://preview.zitadel.com/docs/guides/test-your-app)).

## Reading the session in components

`useSession` from `@zitadel/sdk-next/components` is the hook that `sdk-react` exports, re-exported here by name together with `getSession`, `sessionStore` and the `ZitadelSession*` types. It reads the session in the browser only.

`useSession()` reads whether a user is signed in, and who, for an app's own UI. Use it for header navigation, account menus and route guards, where the stock `ZitadelSession` card is not enough. It binds the framework's reactivity to `sessionStore`. The first component that uses it asks the server, with the same `GET /sessions/me` read that the `ZitadelSession` card performs, and every component that resolves to the same project and proxy path shares that one read, so a header, a menu and a guard cause one request. When the last component leaves, the read is dropped one microtask later, so a later mount reads again.

```tsx
'use client';
import { useSession } from '@zitadel/sdk-next/components';

export function AccountMenu() {
  const { status, session } = useSession({ project });
  if (status === 'loading') return null;
  if (status === 'error') return <span role="alert">Session unavailable</span>;
  return status === 'authenticated'
    ? <a href="/profile">{session?.display ?? session?.identifier ?? 'Account'}</a>
    : <a href="/login">Sign in</a>;
}
```

The options are `project`, `projectId` and `proxyPath`, as the widgets take them. Unset values fall back to `configureZitadel()`, and the proxy path then to `/__nextgen`. Without any project id the snapshot is an `error` with the code `session.no_project`, which is a misconfiguration and not a signed-out visitor. The zero-argument form reads the project that `configureZitadel()` set up in this browser page. The result holds the snapshot's fields and `refresh`:

| Field | Meaning |
| --- | --- |
| `status` | `loading`, `authenticated`, `unauthenticated` or `error`. The server may add values, so handle an unknown one with a default branch. |
| `session` | The signed-in user: `userId`, `identifier`, `identifierProperty` and `display`. It is `null` unless `status` is `authenticated`, and it never carries a token, because the token is an `HttpOnly` cookie that client code cannot read. |
| `error` | `null`, or `{ code, message }` for the latest failed read. `session.no_project` means no project id is known; `session.read_failed` means the server answered something other than a session or a signed-out answer, for example through a misrouted proxy. |
| `isRefreshing` | Whether a read is running while the last answer stays visible. |
| `refresh()` | Reads the session again and updates every component that uses the same project. It resolves with the snapshot of the newest read, which can be a read that started after this call, and it never rejects. A failed read resolves with a snapshot whose `error` is set, and the earlier answer stays visible. |

On a server, and during hydration, the hook reports the `loading` status and reads nothing, so the first client render matches the server markup. Treat `loading` as unknown, not as signed out. A failed read does not mean signed out either: the `error` status means no answer exists yet, and a later failed refresh keeps the last answer and reports `error` beside it, so signed-in UI does not vanish on a transient failure. Do not redirect to the sign-in page on `error`.

Sign-in and sign-out navigate (`postSignInUrl`, `postSignOutUrl`), and the next page load reads the session again. Sign-out can refresh the UI in place: the sign-out handler of the stock session card runs after the session cookie is cleared, so calling `refresh` there updates every component. The stock login widget sets the session cookie only when `post-sign-in-url` is set, after its flow-complete event, so a `refresh` inside the flow-complete handler reads the previous state; read the session after the next page load instead.

```tsx
'use client';
import { ZitadelLogin, useSession } from '@zitadel/sdk-next/components';

export function SignIn() {
  const { refresh } = useSession({ project });
  return <ZitadelLogin project={project} onFlowComplete={() => refresh()} />;
}
```

`useSession` falls back to `configureZitadel()` for the project, so pass `projectId` or call `configureZitadel()` first. The `NEXT_PUBLIC_ZITADEL_PROJECT_ID` fallback belongs to `getSession()` from `@zitadel/sdk-next/session`.

Outside components, `sessionStore({ project })` returns the same shared read: `settled()` resolves with the first answer, for a route guard or loader, and `refresh()` reads again. `getSession({ projectId, proxyPath })` makes a single read that resolves to `{ isAuthenticated, session }`.

## Reading the signed-in user in components

`useUser` from `@zitadel/sdk-next/components` is the hook that `sdk-react` exports, re-exported here by name.

`useUser()` reads who is signed in, for an app's own UI that needs only the user. It is the user view of the session: it shares the read of `useSession()`, so a page that uses both causes one request, and it never carries a token. The options are `project`, `projectId` and `proxyPath`, the same as `useSession()` takes, and unset values fall back to `configureZitadel()`. The result holds `status`, which is `loading`, `authenticated`, `unauthenticated` or `error`; `user`, the client-safe identity or `null`; `error`; `isRefreshing`; and `refresh()`, which reads the session again and updates every component that uses the same project. Call it in a component and read `status` and `user` from the result. `loading` means unknown and `error` means no answer yet, and neither means signed out.

```tsx
import { useUser } from '@zitadel/sdk-next/components';

export function Greeting() {
  const { status, user } = useUser({ projectId: "296547382910273" });
  return status === 'authenticated' ? <p>Hello, {user?.display ?? user?.identifier}</p> : null;
}
```
