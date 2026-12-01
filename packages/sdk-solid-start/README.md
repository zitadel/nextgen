# @zitadel/sdk-solid-start

SolidStart middleware and helpers for Zitadel.

## Installation

```bash
pnpm add @zitadel/sdk-solid-start@latest
```

## Requirements

Peer dependencies: `@solidjs/start ^2.0.0` and `solid-js ^1.8.0`.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Setup

### 1. Middleware

Create `src/middleware.ts` and register it via the `solidStart()` plugin in
`vite.config.ts`:

```ts
// src/middleware.ts
import { createMiddleware } from '@solidjs/start/middleware';
import { createZitadelMiddleware } from '@zitadel/sdk-solid-start/server';

export default createMiddleware(
  createZitadelMiddleware({
    protectedRoutes: ['/admin', '/dashboard*'],
    loginPath: '/login',
  }),
);
```

`url` and `projectSecret` default to `ZITADEL_URL` and `ZITADEL_PROJECT_SECRET`
from the server environment (Nitro loads `.env` / `.env.local` in dev); pass
them only to override.

SolidStart 2 registers this module's default export as an array of h3
middleware, so the config must be wrapped in SolidStart's `createMiddleware`.
Exporting the bare `createZitadelMiddleware(...)` object registers nothing and
`/__nextgen/*` 404s.

```ts
// vite.config.ts
import { defineConfig } from 'vite';
import { solidStart } from '@solidjs/start/config';
import { nitro } from 'nitro/vite';

export default defineConfig({
  plugins: [solidStart({ middleware: './src/middleware.ts' }), nitro()],
});
```

The middleware runs on every request and does three things in one pass:

1. **Proxies** `/__nextgen/*` requests to the auth backend. The project secret
   is attached as the bearer only on the `POST /sessions/exchange` handoff, and
   never reaches the browser.
2. **Verifies** the session JWT via JWKS using the Web Crypto API and writes the
   result to `event.locals.zitadelAuth`.
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `<zitadel-login>` returns after sign-in.

To compose with your own handlers, spread the config's `onRequest`:

```ts
import { createMiddleware } from '@solidjs/start/middleware';
import { createZitadelMiddleware } from '@zitadel/sdk-solid-start/server';

export default createMiddleware({
  onRequest: [...createZitadelMiddleware({ /* … */ }).onRequest, myOnRequest],
});
```

### 2. Reading auth in a server function or route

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

`protectedRoutes` guards full page loads (a direct visit or a reload): the
middleware redirects before anything renders. Client-side navigation, such as
following an `<A>` link to `/profile`, does not request the page from the
server, so the middleware does not run. There the `ZitadelSession` card is the
guard: when it finds no session it navigates to its `postSignOutUrl`, so a
signed-out visitor still ends at `/login`.

To keep a route from rendering at all without a session, check the session in a
server query and preload it. The query runs on the server on client-side
navigation too, and its `redirect` sends the visitor to `/login` before the
route renders:

```tsx
// src/routes/profile.tsx
import { createAsync, query, redirect, type RouteDefinition } from '@solidjs/router';
import { getRequestEvent } from 'solid-js/web';
import { getAuth } from '@zitadel/sdk-solid-start/server';

const requireSession = query(async () => {
  'use server';
  const auth = getAuth(getRequestEvent()!);
  if (!auth.isAuthenticated) throw redirect('/login');
  return auth.session.userId;
}, 'session');

export const route = {
  preload: () => requireSession(),
} satisfies RouteDefinition;

export default function Profile() {
  const userId = createAsync(() => requireSession(), { deferStream: true });
  return <p>Signed in as {userId()}</p>;
}
```

### 3. Render the login widget

Render `ZitadelLogin` from `@zitadel/sdk-solid-start/components`. It re-exports the widgets of
`@zitadel/sdk-solid`, so this one package is all the app installs.

Load it with SolidStart's `clientOnly`, so the widget is created in the browser
with its config in place: its config is set as element properties, which
server-rendered markup cannot carry. `clientOnly` also keeps
`@zitadel/sdk-solid-start/components`, which registers the custom elements when its module is
imported, out of the server render:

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

Pass `projectId` / `proxyPath` as props rather than a `configureZitadel`
handle: building the handle means importing `@zitadel/sdk-solid-start/components` at
module scope, outside the client-only boundary.

`ZitadelSession` renders the signed-in "signed in as" card with a sign-out
button, and `ZitadelLogout` a sign-out control on its own. Load them the same
way:

```tsx
const ZitadelSession = clientOnly(() =>
  import('@zitadel/sdk-solid-start/components').then((m) => ({ default: m.ZitadelSession })),
);

export default function Profile() {
  return (
    <ZitadelSession
      projectId={import.meta.env.VITE_ZITADEL_PROJECT_ID}
      proxyPath="/__nextgen"
      postSignOutUrl="/login"
    />
  );
}
```

The widgets' events surface as optional callbacks: `onFlowStep`, `onFlowInput`,
`onFlowComplete`, `onFlowRedirect` and `onFlowError` on `ZitadelLogin`, and
`onSignout` on `ZitadelLogout` and `ZitadelSession`. To show work-email copy for
a business audience, pass `locales={businessLocales}`; both come from
`@zitadel/sdk-solid-start/components`, so wrap the widget inside the `clientOnly` loader:

```tsx
const ZitadelLogin = clientOnly(() =>
  import('@zitadel/sdk-solid-start/components').then(({ ZitadelLogin: Login, businessLocales }) => ({
    default: (props: ComponentProps<typeof Login>) => (
      <Login {...props} locales={businessLocales} />
    ),
  })),
);
```

## Middleware options

An empty `url` or `projectSecret`, whether in the options or in the environment, counts as unset and falls back to the next source and then to the default (`http://localhost:8080` for `url`). `projectSecret` is a plain option of every server SDK. A route in `protectedRoutes` matches the raw path and the percent-decoded path, so `/%61dmin` is protected like `/admin`.

| Option              | Type                 | Default                      | Description                                                          |
| ------------------- | -------------------- | ---------------------------- | -------------------------------------------------------------------- |
| `url`               | `string`             | `ZITADEL_URL` env            | Full URL of the Zitadel auth backend. A trailing slash is ignored.   |
| `projectSecret`     | `string`             | `ZITADEL_PROJECT_SECRET` env | Project secret, sent as the bearer on the handoff exchange only           |
| `projectId`         | `string`             | `ZITADEL_PROJECT_ID`, else `VITE_ZITADEL_PROJECT_ID` env | The project this app signs its users in to. A session of any other project on the server reads as signed out and keeps its cookie; with no project, no session counts |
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

A signed-out request for a protected route is redirected with an absolute URL on the origin of the request, such as `https://app.example.com/login?next=%2Fadmin`. The proxy forwards a client's `x-forwarded-host` and `x-forwarded-proto` unchanged and sets them from the request only when the client sent none. It cannot tell a trusted CDN or load balancer from a client, and the server builds the OAuth issuer and the `Secure` decision for session cookies from those headers, so strip them at the edge when clients can reach the app directly.

## Testing

To test an app that uses this SDK end to end, against a real local Zitadel server, use [`@zitadel/testing`](https://github.com/zitadel/nextgen/tree/main/packages/testing#readme) ([guide](https://preview.zitadel.com/docs/guides/test-your-app)).

## Reading the session in components

`createSession` from `@zitadel/sdk-solid-start/components` is the hook that `sdk-solid` exports, re-exported here by name together with `sessionStore` and the `ZitadelSession*` types. It reads the session in the browser only.

`createSession()` reads whether a user is signed in, and who, for an app's own UI. Use it for header navigation, account menus and route guards, where the stock `ZitadelSession` card is not enough. It binds the framework's reactivity to `sessionStore`. The first component that uses it asks the server, with the same `GET /sessions/me` read that the `ZitadelSession` card performs, and every component that passes the same options shares that one read, so a header, a menu and a guard cause one request. Handles are keyed on the resolved project, and the project is read per request, so `createSession()` and `createSession({ projectId })` share one read once `configureZitadel()` has configured that project. When the last component leaves, the answer is kept for one second after that final leave and then dropped, so a mount after that reads again, while a mount within that second keeps the answer. A mounted hook reads again only on `refresh`: a change of the configuration does not restart it, and the next `refresh` reads the newly configured project.

```tsx
import { createSession } from '@zitadel/sdk-solid-start/components';
import { Show } from 'solid-js';

export function AccountMenu() {
  const session = createSession({ project });
  return (
    <Show when={session.status !== 'loading'}>
      <Show when={session.status !== 'error'} fallback={<span role="alert">Session unavailable</span>}>
        <Show when={session.status === 'authenticated'} fallback={<a href="/login">Sign in</a>}>
          <a href="/profile">{session.session?.display ?? session.session?.identifier ?? 'Account'}</a>
        </Show>
      </Show>
    </Show>
  );
}
```

Read the result by property access, so that `session.status` stays reactive in JSX; do not destructure it, because that reads it once.

The options are `project`, `projectId` and `proxyPath`, as the widgets take them. Unset values fall back to `configureZitadel()`, and the proxy path then to `/__nextgen`. Without any project id the snapshot is an `error` with the code `session.no_project`, which is a misconfiguration and not a signed-out visitor. The zero-argument form reads the project that `configureZitadel()` set up in this browser page. The result holds the snapshot's fields and `refresh`:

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
import { ZitadelLogin, createSession } from '@zitadel/sdk-solid-start/components';

export function SignIn() {
  const session = createSession({ project });
  return <ZitadelLogin project={project} />;
}
```

Outside components, `sessionStore({ project })` returns the same shared read: `settled()` resolves with the first answer, for a route guard or loader, and `refresh()` reads again.

## Reading the signed-in user in components

`createUser` from `@zitadel/sdk-solid-start/components` is the hook that `sdk-solid` exports, re-exported here by name.

`createUser()` reads who is signed in, for an app's own UI that needs only the user. It is the user view of the session: it shares the read of `createSession()` for the same options, so a page that uses both with the same options causes one request (handles are keyed on the options as passed, and the project is read per request), and it never carries a token. It keeps its answer for one second after the final leave, and a mounted hook reads again only on `refresh()`, so a change of the configuration does not restart it. The options are `project`, `projectId` and `proxyPath`, the same as `createSession()` takes, and unset values fall back to `configureZitadel()`. The result holds `status`, which is `loading`, `authenticated`, `unauthenticated` or `error`; `user`, the client-safe identity or `null`; `error`; `isRefreshing`; and `refresh()`, which reads the session again and updates every component that passes the same options. Read the result by property access, as in `user.status`, so it stays reactive in JSX; do not destructure it. `loading` means unknown and `error` means no answer yet, and neither means signed out.

```tsx
import { createUser } from '@zitadel/sdk-solid-start/components';
import { Show } from 'solid-js';

export function Greeting() {
  const user = createUser({ projectId: "296547382910273" });
  return (
    <Show when={user.status === 'authenticated'}>
      <p>Hello, {user.user?.display ?? user.user?.identifier}</p>
    </Show>
  );
}
```
