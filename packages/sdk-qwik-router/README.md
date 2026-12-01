# @zitadel/sdk-qwik-router

Qwik Router request handler and helpers for Zitadel.

> **Qwik 2 required.** This SDK peers Qwik 2 — `@qwik.dev/core` and
> `@qwik.dev/router` (Qwik Router, which Qwik 2 renamed from Qwik City,
> `@builder.io/qwik-city`), which run on Vite 8. A Qwik 1 app (`@builder.io/qwik`) is not
> supported: the login widget is built on `@zitadel/sdk-qwik`, which requires
> Qwik 2. Migrate the app to `@qwik.dev/*` first.

## Installation

```bash
pnpm add -D @zitadel/sdk-qwik-router@latest
```

Install it as a dev dependency: Qwik bundles `devDependencies` into the server
build and leaves `dependencies` external, and ecosystem packages belong in the
bundle. Qwik's starter `vite.config.ts` also throws if a package is listed in
both sections.

## Requirements

Peer dependencies: `@qwik.dev/core` and `@qwik.dev/router`, both `^2.0.0-beta.45`.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Setup

### 1. Request handler

Add a root plugin, e.g. `src/routes/plugin@zitadel.ts`:

```ts
import { createZitadelOnRequest } from '@zitadel/sdk-qwik-router/server';

export const onRequest = createZitadelOnRequest({
  protectedRoutes: ['/admin', '/dashboard*'],
  loginPath: '/login',
});
```

`url` and `projectSecret` default to `ZITADEL_URL` and `ZITADEL_PROJECT_SECRET`,
read per request from Qwik Router's `requestEvent.env` — which is where Vite loads
`.env` / `.env.local`, not `process.env` — falling back to `process.env`. Pass
them explicitly only to override that.

The handler runs on every request and does three things in one pass:

1. **Proxies** `/__nextgen/*` requests to the auth backend. The project secret
   is attached as the bearer only on the `POST /sessions/exchange` handoff, and
   never reaches the browser.
2. **Verifies** the session JWT via JWKS using the Web Crypto API and stores the
   result on `requestEvent.sharedMap`.
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `<zitadel-login>` returns after sign-in.

To run alongside your own `onRequest`, export an array — Qwik Router runs them in
order:

```ts
export const onRequest = [createZitadelOnRequest({ /* … */ }), myOnRequest];
```

### 2. Reading auth in a loader, action, or endpoint

```ts
import { routeLoader$ } from '@qwik.dev/router';
import { getAuth } from '@zitadel/sdk-qwik-router/server';

export const useUser = routeLoader$((ev) => {
  const auth = getAuth(ev);
  if (!auth.isAuthenticated) throw ev.redirect(302, '/login');
  return { userId: auth.session.userId };
});
```

`protectedRoutes` guards full page loads (a direct visit or a reload): the
handler redirects before anything renders. Do not rely on it for client-side
`<Link>` navigation, which does not load the page from the server. There the
`ZitadelSession` card is the guard: when it finds no session it navigates to its
`postSignOutUrl`, so a signed-out visitor still ends at `/login`.

To keep a route from rendering at all without a session, export a loader like
the one above from the route itself. Qwik Router runs a route's `routeLoader$` on
the server for a `<Link>` navigation too, so its redirect sends the visitor to
`/login` before the route renders:

```tsx
// src/routes/profile/index.tsx
import { component$ } from '@qwik.dev/core';
import { routeLoader$ } from '@qwik.dev/router';
import { getAuth } from '@zitadel/sdk-qwik-router/server';

export const useSessionState = routeLoader$((ev) => {
  const auth = getAuth(ev);
  if (!auth.isAuthenticated) throw ev.redirect(302, '/login');
  return { userId: auth.session.userId };
});

export default component$(() => {
  const session = useSessionState();
  return <p>Signed in as {session.value.userId}</p>;
});
```

### 3. Render the login widget

Render `ZitadelLogin` from `@zitadel/sdk-qwik-router/components`. It re-exports the widgets of
`@zitadel/sdk-qwik`, so this one dev dependency is all the app installs.

```tsx
import { component$ } from '@qwik.dev/core';
import { ZitadelLogin, configureZitadel } from '@zitadel/sdk-qwik-router/components';

const project = configureZitadel({ projectId: 'demo', proxyPath: '/__nextgen' });

export default component$(() => {
  return <ZitadelLogin project={project} purpose="login" postSignInUrl="/admin" />;
});
```

`ZitadelSession` renders the signed-in "signed in as" card with a sign-out
button, and `ZitadelLogout` a sign-out control on its own:

```tsx
import { component$ } from '@qwik.dev/core';
import { ZitadelSession, configureZitadel } from '@zitadel/sdk-qwik-router/components';

const project = configureZitadel({ projectId: 'demo', proxyPath: '/__nextgen' });

export default component$(() => {
  return <ZitadelSession project={project} postSignOutUrl="/login" />;
});
```

The widgets' events surface as optional QRL callbacks: `onFlowStep$`,
`onFlowInput$`, `onFlowComplete$`, `onFlowRedirect$` and `onFlowError$` on
`ZitadelLogin`, and `onSignout$` on `ZitadelLogout` and `ZitadelSession`. Pass
`locales={businessLocales}` (exported from `@zitadel/sdk-qwik-router/components`) to show
work-email copy for a business audience.

## Handler options

An empty `url` or `projectSecret`, whether in the options or in the environment, counts as unset and falls back to the next source and then to the default (`http://localhost:8080` for `url`). `projectSecret` is a plain option of every server SDK. A route in `protectedRoutes` matches the raw path and the percent-decoded path, so `/%61dmin` is protected like `/admin`.

| Option              | Type                 | Default                      | Description                                                          |
| ------------------- | -------------------- | ---------------------------- | -------------------------------------------------------------------- |
| `url`               | `string`             | `ZITADEL_URL` env            | Full URL of the Zitadel auth backend. A trailing slash is ignored.   |
| `projectSecret`     | `string`             | `ZITADEL_PROJECT_SECRET` env | Project secret, sent as the bearer on the handoff exchange only           |
| `projectId`         | `string`             | `ZITADEL_PROJECT_ID`, else `PUBLIC_ZITADEL_PROJECT_ID` env | The project this app signs its users in to. A session of any other project on the server reads as signed out and keeps its cookie; with no project, no session counts |
| `proxyPath`         | `string`             | `"/__nextgen"`               | Path prefix proxied to the auth backend                              |
| `protectedRoutes`   | `string[]`           | `[]`                         | Paths requiring a valid session. Trailing `*` matches sub-paths      |
| `ignoredRoutes`     | `string[]`           | `[]`                         | Paths skipped entirely — no JWT check. Trailing `*` matches sub-paths |
| `loginPath`         | `string`             | `"/login"`                   | Where to redirect unauthenticated users                              |
| `allowedAlgorithms` | `string[]`           | `["RS256", "ES256"]`         | JWT `alg` values to accept                                           |
| `allowedTokenTypes` | `string[]`           | `["JWT", "at+JWT"]`          | Accepted `typ` header values (case-insensitive)                     |
| `clockSkewMs`       | `number`             | `5000`                       | Clock skew tolerance in ms for `exp`, `nbf`, `iat`                  |
| `jwksTimeoutMs`     | `number`             | `5000`                       | Timeout in ms for JWKS endpoint requests                            |
| `proxyTimeoutMs`    | `number`             | `5000`                       | Timeout in ms for upstream proxy requests                           |
| `audience`          | `string \| string[]` | not validated                | Expected `aud` claim value(s)                                       |

A signed-out request for a protected route is redirected with an absolute URL on the origin of the request, such as `https://app.example.com/login?next=%2Fadmin`, as in every server SDK. The proxy forwards a client's `x-forwarded-host` and `x-forwarded-proto` unchanged and sets them from the request only when the client sent none. It cannot tell a trusted CDN or load balancer from a client, and the server builds the OAuth issuer and the `Secure` decision for session cookies from those headers, so strip them at the edge when clients can reach the app directly.

## Testing

To test an app that uses this SDK end to end, against a real local Zitadel server, use [`@zitadel/testing`](https://github.com/zitadel/nextgen/tree/main/packages/testing#readme) ([guide](https://preview.zitadel.com/docs/guides/test-your-app)).

## Reading the session in components

`useSession` from `@zitadel/sdk-qwik-router/components` is the hook that `sdk-qwik` exports, re-exported here by name together with `sessionStore` and the `ZitadelSession*` types. It reads the session in the browser only.

`useSession()` reads whether a user is signed in, and who, for an app's own UI. Use it for header navigation, account menus and route guards, where the stock `ZitadelSession` card is not enough. It binds the framework's reactivity to `sessionStore`. The first component that uses it asks the server, with the same `GET /sessions/me` read that the `ZitadelSession` card performs, and every component that passes the same options shares that one read, so a header, a menu and a guard cause one request. Handles are keyed on the resolved project, and the project is read per request, so `useSession()` and `useSession({ projectId })` share one read once `configureZitadel()` has configured that project. When the last component leaves, the answer is kept for one second after that final leave and then dropped, so a mount after that reads again, while a mount within that second keeps the answer. A mounted hook reads again only on `refresh`: a change of the configuration does not restart it, and the next `refresh` reads the newly configured project.

```tsx
import { component$ } from '@qwik.dev/core';
import { useSession } from '@zitadel/sdk-qwik-router/components';

export const AccountMenu = component$(() => {
  const session = useSession({ project });
  if (session.status === 'loading') return null;
  if (session.status === 'error') return <span role="alert">Session unavailable</span>;
  return session.status === 'authenticated'
    ? <a href="/profile">{session.session?.display ?? session.session?.identifier ?? 'Account'}</a>
    : <a href="/login">Sign in</a>;
});
```

The result is a Qwik store: read its fields in the component's JSX or in a `track` call, and do not destructure the result before the JSX, because a copied value no longer updates. `refresh` is a QRL, so it is serializable and callable from other QRLs and event handlers.

The options are `project`, `projectId` and `proxyPath`, as the widgets take them. Unset values fall back to `configureZitadel()`, and the proxy path then to `/__nextgen`. Without any project id the snapshot is an `error` with the code `session.no_project`, which is a misconfiguration and not a signed-out visitor. The zero-argument form reads the project that `configureZitadel()` set up in this browser page; in Qwik Router, pass `project` or `projectId`, because a route's `configureZitadel()` call does not run in the browser. The result holds the snapshot's fields and `refresh`:

| Field | Meaning |
| --- | --- |
| `status` | `loading`, `authenticated`, `unauthenticated` or `error`. The server may add values, so handle an unknown one with a default branch. |
| `session` | The signed-in user: `userId`, `identifier`, `identifierProperty` and `display`. It is `null` unless `status` is `authenticated`, and it never carries a token, because the token is an `HttpOnly` cookie that client code cannot read. |
| `error` | `null`, or `{ code, message }` for the latest failed read. `session.no_project` means no project id is known; `session.read_failed` means the server answered something other than a session or a signed-out answer, for example through a misrouted proxy. |
| `isRefreshing` | Whether a read is running while the last answer stays visible. |
| `refresh()` | Reads the session again and updates every component that passes the same options. It resolves with the snapshot of the newest read, which can be a read that started after this call, and it never rejects. A failed read resolves with a snapshot whose `error` is set, and the earlier answer stays visible. |

On a server, and during hydration, the hook reports the `loading` status and reads nothing, so the first client render matches the server markup. Treat `loading` as unknown, not as signed out. A failed read does not mean signed out either: the `error` status means no answer exists yet, and a later failed refresh keeps the last answer and reports `error` beside it, so signed-in UI does not vanish on a transient failure. Do not redirect to the sign-in page on `error`.

Sign-in and sign-out navigate (`postSignInUrl`, `postSignOutUrl`), and the next page load reads the session again. Sign-out can refresh the UI in place: the sign-out handler of the stock session card runs after the session cookie is cleared, so calling `refresh` there updates every component. The stock login widget sets the session cookie only when `post-sign-in-url` is set, after its flow-complete event, so a `refresh` inside the flow-complete handler reads the previous state; read the session after the next page load instead.

```tsx
import { component$ } from '@qwik.dev/core';
import { ZitadelLogin, useSession } from '@zitadel/sdk-qwik-router/components';

export const SignIn = component$(() => {
  const session = useSession({ project });
  return <ZitadelLogin project={project} />;
});
```

Outside components, `sessionStore({ project })` returns the same shared read: `settled()` resolves with the first answer, for a route guard or loader, and `refresh()` reads again.

## Reading the signed-in user in components

`useUser` from `@zitadel/sdk-qwik-router/components` is the hook that `sdk-qwik` exports, re-exported here by name.

`useUser()` reads who is signed in, for an app's own UI that needs only the user. It is the user view of the session: it shares the read of `useSession()` for the same options, so a page that uses both with the same options causes one request (handles are keyed on the options as passed, and the project is read per request), and it never carries a token. It keeps its answer for one second after the final leave, and a mounted hook reads again only on `refresh()`, so a change of the configuration does not restart it. The options are `project`, `projectId` and `proxyPath`, the same as `useSession()` takes, and unset values fall back to `configureZitadel()`. The result holds `status`, which is `loading`, `authenticated`, `unauthenticated` or `error`; `user`, the client-safe identity or `null`; `error`; `isRefreshing`; and `refresh()`, which reads the session again and updates every component that passes the same options. The result is a Qwik store, so read its fields in the component's JSX and do not destructure it before the JSX. `loading` means unknown and `error` means no answer yet, and neither means signed out.

```tsx
import { component$ } from '@qwik.dev/core';
import { useUser } from '@zitadel/sdk-qwik-router/components';

export const Greeting = component$(() => {
  const user = useUser({ projectId: "296547382910273" });
  return user.status === 'authenticated' ? <p>Hello, {user.user?.display ?? user.user?.identifier}</p> : null;
});
```
