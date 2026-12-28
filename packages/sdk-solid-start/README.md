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
   is attached as the bearer only on the `POST /projects/{project_id}/sessions/exchange` handoff, and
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
server, so the middleware does not run, and nothing else redirects: the
`ZitadelSession` card shows no one signed in and stays on the page, and it goes
to its `postSignOutUrl` only after its sign-out button is pressed.

`ensureAuthenticated(getRequestEvent()!)` is the guard for a page or server function: it returns the signed-in state, so `session` needs no null check. A signed-out visitor is redirected with `303` to `loginPath` (default: the `loginPath` of the middleware, else `/login`), with the page they asked for in `next`, so the sign-in page can return them there. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control or bidirectional control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId` (at most 128 characters and no control or bidirectional control character), such as `ensureAuthenticated(getRequestEvent()!, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose`, `accountName` or `teamId` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. When the session cannot be judged yet, it answers `503` and never redirects. `ensureUnauthenticated(getRequestEvent()!, { redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a visitor with a sign-in pending, an `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account` in the URL, stays on the page, and so does a signed-out visitor or one whose session cannot be judged. A plain API route (`src/routes/x.ts`) is not covered: SolidStart's server (h3) turns any thrown non-`Error` value into a `500`, so a thrown redirect or `503` is never sent. In an API route, read `getAuth` and answer with a returned `Response` yourself.

To keep a route from rendering at all without a session, check the session in a
server query and preload it. The query runs on the server on client-side
navigation too, and `ensureAuthenticated` stops the request before the route
renders:

```tsx
// src/routes/profile.tsx
import { createAsync, query, type RouteDefinition } from '@solidjs/router';
import { getRequestEvent } from 'solid-js/web';
import { ensureAuthenticated } from '@zitadel/sdk-solid-start/server';

const requireSession = query(async () => {
  'use server';
  const { session } = ensureAuthenticated(getRequestEvent()!);
  return session.userId;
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

## Serving under a base path

If the app is served under a base path such as `/base`, the framework rejects the proxy path `/__nextgen`, because it lies outside the base. Serve the proxy under the base instead: set `proxyPath` to `/base/__nextgen` in the middleware and in `configureZitadel`, and put the base in front of `protectedRoutes`, `loginPath` and the widgets' `postSignInUrl` and `postSignOutUrl`. The two `proxyPath` values must match.

Without a base path:

```ts
createZitadelMiddleware({
  protectedRoutes: ['/admin'],
  loginPath: '/login',
});
```

Under `/base`:

```ts
createZitadelMiddleware({
  proxyPath: '/base/__nextgen',
  protectedRoutes: ['/base/admin'],
  loginPath: '/base/login',
});

configureZitadel({ projectId: '<project id>', proxyPath: '/base/__nextgen' });
```

## Middleware options

An empty `url` or `projectSecret`, whether in the options or in the environment, counts as unset and falls back to the next source and then to the default (`http://localhost:8080` for `url`). `projectSecret` is a plain option of every server SDK. A route in `protectedRoutes` matches its page however the path is spelled, so `/Admin` and `/%61dmin` are protected like `/admin`.

| Option              | Type                 | Default                      | Description                                                          |
| ------------------- | -------------------- | ---------------------------- | -------------------------------------------------------------------- |
| `url`               | `string`             | `ZITADEL_URL` env            | Full URL of the Zitadel auth backend. A trailing slash is ignored.   |
| `projectSecret`     | `string`             | `ZITADEL_PROJECT_SECRET` env | Project secret, sent as the bearer on the handoff exchange only           |
| `projectId`         | `string`             | `ZITADEL_PROJECT_ID`, else `VITE_ZITADEL_PROJECT_ID` env | The project this app signs its users in to. A session of any other project on the server reads as signed out and keeps its cookie; with no project, no session counts |
| `proxyPath`         | `string`             | `"/__nextgen"`               | Path prefix proxied to the auth backend                              |
| `protectedRoutes`   | `string[]`           | `[]`                         | Paths requiring a valid session. Trailing `*` matches sub-paths      |
| `ignoredRoutes`     | `string[]`           | `[]`                         | Paths skipped entirely — no JWT check. Trailing `*` matches sub-paths |
| `loginPath`         | `string`             | `"/login"`                   | Where to redirect unauthenticated users                              |
| `signInOptions`     | `object`             | unset                        | The `ensureAuthenticated()` options, for the redirect                |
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

`useSession` from `@zitadel/sdk-solid-start/components` is the hook that `sdk-solid` exports, re-exported here by name together with `sessionStore` and the `ZitadelSession*` types. It reads the session in the browser only.

The session hooks read the project only from `configureZitadel()`, and the widget routes above never call it, because they pass `projectId` and `proxyPath` as props. Call it once at the top of `src/entry-client.tsx`, which every page runs in the browser:

```tsx
import { configureZitadel } from '@zitadel/sdk-solid-start/client';

configureZitadel({
  projectId: import.meta.env.VITE_ZITADEL_PROJECT_ID ?? '',
  proxyPath: '/__nextgen',
});
```

Load a component that calls `useSession()` or `useUser()` with `clientOnly`, as the widgets are loaded, because `@zitadel/sdk-solid-start/components` registers custom elements when it is imported:

```tsx
import { clientOnly } from '@solidjs/start';

const AccountMenu = clientOnly(() => import('./AccountMenu'));
```

`useSession()` reads whether a user is signed in, and who, for an app's own UI. Use it for header navigation, account menus and other UI, where the stock `ZitadelSession` card is not enough. A route guard or loader is not a component: there, await `sessionStore().settled()` in the browser. It binds the framework's reactivity to `sessionStore`. The first component that uses it asks the server, with the same `GET /projects/{project_id}/sessions/me` read that the `ZitadelSession` card performs, and every component that uses the hook shares that one read, so a header, a menu and a profile link cause one request. The answer is kept for the rest of the page's life, so a component that mounts later reuses it instead of asking again; the store reads again on `refresh`, when another tab of the site signs in or out with the components or `signOut()`, when the Back button restores the page and once `configureZitadel()` supplies a missing project. A failed read is kept until one of these reads again. A mounted hook also reads again by itself when `configureZitadel()` stores a configuration for the first time, so a hook that showed `session.no_project` moves to its real answer, and it shows a sign-out by `signOut()` or the stock components at once.

```tsx
import { useSession } from '@zitadel/sdk-solid-start/components';
import { Show } from 'solid-js';

export default function AccountMenu() {
  const session = useSession();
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

The project and proxy path come from `configureZitadel()`, and the proxy path falls back to `/__nextgen`. Without any project id the snapshot is an `error` with the code `session.no_project`, which is a misconfiguration and not a signed-out visitor. The result holds the snapshot's fields and `refresh`:

| Field | Meaning |
| --- | --- |
| `status` | `loading`, `authenticated`, `unauthenticated` or `error`. The server may add values, so handle an unknown one with a default branch. |
| `session` | The signed-in user: `userId`, `identifier`, `identifierProperty` and `display`. It is `null` unless `status` is `authenticated`, and it never carries a token, because the token is an `HttpOnly` cookie that client code cannot read. |
| `error` | `null`, or `{ code, message }` for the latest failed read. `session.no_project` means no project id is known; `session.read_failed` means the server answered something other than a session or a signed-out answer, for example through a misrouted proxy. |
| `isRefreshing` | Whether a read is running while the last answer stays visible. |
| `refresh()` | Reads the session again and updates every component that uses the hook. It resolves with the snapshot of the newest read, which can be a read that started after this call, and it never rejects. A failed read resolves with a snapshot whose `error` is set, and the earlier answer stays visible. |

On a server, and during hydration, the hook reports the `loading` status and reads nothing, so the first client render matches the server markup. Treat `loading` as unknown, not as signed out. A failed read does not mean signed out either: the `error` status means no answer exists yet, and a later failed refresh keeps the last answer and reports `error` beside it, so signed-in UI does not vanish on a transient failure. Do not redirect to the sign-in page on `error`.

Sign-in and sign-out navigate (`postSignInUrl`, `postSignOutUrl`), and the next page load reads the session again. A sign-out in place updates every component by itself: the hook shares the session with `signOut()` and with the stock session and logout components, so it shows their sign-out without another read. The hook does not read again on the flow-complete event, which fires before the sign-in is exchanged for the session cookie. An app that completes a sign-in in place and exchanges the handoff itself calls `refresh` once its exchange is done.

Outside components in the browser, `sessionStore()` returns the same shared read: `settled()` resolves with the newest answer once no read is running, for a guard that runs in the browser, and `refresh()` reads again. On a server it reads nothing: `settled()` and `refresh()` resolve with `loading` at once, so a guard or loader that runs on the server reads the session with `getAuth()` instead.

## Signing in and signing out

Reading the session is a hook, and doing something with it is a function. `signIn` and `signOut` are plain functions: call them from an event handler or any other code in the browser. They are not hooks and need no component. On a server `signIn` throws and `signOut` rejects.

```ts
import { signIn, signOut } from "@zitadel/sdk-solid-start/components";

signIn({ redirectTo: "/reports" });

await signOut({ redirectTo: "/" });
```

`signIn({ redirectTo, loginPath })` sends the browser to `loginPath`, which is `/login` unless you pass another, with `?next=<redirectTo>` when you pass `redirectTo`. `ZitadelLogin` on that page returns to the path after sign-in, if it has a `postSignInUrl`. `loginPath` must be on your app's own origin, and includes your base path if the app has one, as in `/app/login`. `redirectTo` must be a path on your app's own origin, such as `/reports?tab=open`; anything else throws and nothing is navigated.

`signIn({ redirectTo, loginPath, accountName, flowPurpose, teamId })` also puts `accountName`, `flowPurpose` and `teamId` on the login URL as the `account_name`, `flow_purpose` and `team_id` query parameters, next to `next`. Omitted options add nothing. An invalid `flowPurpose`, `accountName` or `teamId` is refused with the error code `E_ZITADEL_NAVIGATION_REFUSED`, and nothing is navigated; the message never holds the account name. For example, `signIn({ accountName: "ada@example.com", flowPurpose: "register" })` goes to `/login?account_name=ada%40example.com&flow_purpose=register`.

`signOut({ redirectTo })` revokes the session in the project of `configureZitadel()`, and then navigates to `redirectTo` when you pass one. When it ends a session, it tells the other tabs of the site as `ZitadelLogout` does and fires `zitadel-signout` on `document`. A user who is already signed out counts as success and gets no event, unless the page still showed that user: then the event fires once. Unless `redirectTo` leaves the page, the session hooks and a mounted `ZitadelSession` or `ZitadelLogout` then show the user as signed out. `configureZitadel()` must have run on the page that calls `signOut`, not only on the login page, otherwise the promise rejects. If the server does not answer a request within 10 seconds, the promise rejects and nothing is navigated. A `redirectTo` that is not an http or https target is refused before the session is touched. Calls made at the same time share one request and only one fires the event.

## Reacting to sign-in and sign-out

Subscribing is a function too. `onSignedIn(callback)` and `onSignedOut(callback)` call your code when the user signs in or out while the page is open, and each returns the function that stops listening. They are not hooks and need no component.

```ts
import { onSignedIn, onSignedOut } from "@zitadel/sdk-solid-start/components";

onSignedIn((session) => {
  console.log(`Welcome, ${session.display ?? session.userId}`);
});

const stopListening = onSignedOut(() => {
  window.location.assign("/login");
});

// Later, when the code that listens goes away:
stopListening();
```

Each change is reported once, however it happens: `signOut()`, a widget that signs in without leaving the page, another tab of the site, or a session read that finds a different answer. `onSignedIn` receives the session as `sessionStore()` holds it. A change from one user straight to another calls `onSignedOut` first and then `onSignedIn`, and the session already shows the new user when `onSignedOut` runs, so do not sign the new user out there. A `signOut({ redirectTo })` that leaves the page is reported by `onSignedOut` before the page goes. `signIn()` navigates away, so the page that calls it hears nothing, and the page it reaches loads already signed in. A sign-in widget shows the session as `loading` while it reads the new user, which can remove signed-out content, so register `onSignedIn` outside it. Neither function is called for a page that loads already signed in or already signed out, and neither is called while the session is `loading` or in `error`. Call them before or after `configureZitadel()`: they start listening once the project is known. A callback that throws is reported with `console.error` and stops neither the other callbacks nor the session store. On a server they do nothing and return a function that does nothing.

## Showing content by session

`ZitadelSignedIn` shows its content only while a user is signed in, and `ZitadelSignedOut` only while no user is signed in. They take no props.

```tsx
import { ZitadelSignedIn, ZitadelSignedOut } from '@zitadel/sdk-solid-start/components';

export function Header() {
  return (
    <>
      <ZitadelSignedIn>
        <a href="/profile">Profile</a>
      </ZitadelSignedIn>
      <ZitadelSignedOut>
        <a href="/login">Sign in</a>
      </ZitadelSignedOut>
    </>
  );
}
```

They read the same session as `useSession()`. Neither shows anything on the server, while the session is loading or when the first read failed. To render those states, use `useSession()`. A session that is revoked elsewhere shows after `refresh()` or a reload.

They are for display only and are not access control. Do not put private data inside them, and protect pages and data on the server.

Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page.

Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.

## Reading the signed-in user in components

`useUser` from `@zitadel/sdk-solid-start/components` is the hook that `sdk-solid` exports, re-exported here by name.

`useUser()` reads who is signed in, for an app's own UI that needs only the user. It is the user view of the session: it shares the read of `useSession()` so a page that uses both causes one request, and it never carries a token. It keeps its answer for the rest of the page's life, as the session hook does, and it reads again whenever the session hook does. The result holds `status`, which is `loading`, `authenticated`, `unauthenticated` or `error`; `user`, the client-safe identity or `null`; `error`; `isRefreshing`; and `refresh()`, which reads the session again and updates every component that uses the hook. Read the result by property access, as in `user.status`, so it stays reactive in JSX; do not destructure it. `loading` means unknown and `error` means no answer yet, and neither means signed out.

```tsx
import { useUser } from '@zitadel/sdk-solid-start/components';
import { Show } from 'solid-js';

export function Greeting() {
  const user = useUser();
  return (
    <Show when={user.status === 'authenticated'}>
      <p>Hello, {user.user?.display ?? user.user?.identifier}</p>
    </Show>
  );
}
```
