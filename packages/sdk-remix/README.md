# @zitadel/sdk-remix

Remix middleware and helpers for Zitadel.

## Installation

```bash
pnpm add @zitadel/sdk-remix@latest
```

## Requirements

Peer dependencies: `remix ^3.5.0`.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Setup

Run `zitadel project create` in the app's directory. It creates the project and writes `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET` to `.env.local`. Pass the origin your dev server listens on, for example `--origin http://localhost:3000`, and `--public-prefix PUBLIC_`, which also writes `PUBLIC_ZITADEL_PROJECT_ID` for the browser code. A Remix server runs on plain Node, which does not read `.env.local`, so start it with `node --env-file-if-exists=.env.local`. Read the settings on the server only, from the process environment. The project secret must never reach the browser.

### 1. Server middleware

Create the middleware once and put it in the middleware list of your router. It must run before any route that reads the session:

```ts
import { createRouter } from 'remix/router';
import { createZitadelMiddleware } from '@zitadel/sdk-remix/server';

export const router = createRouter({
  middleware: [
    createZitadelMiddleware({
      url: process.env.ZITADEL_URL,
      projectId: process.env.ZITADEL_PROJECT_ID,
      projectSecret: process.env.ZITADEL_PROJECT_SECRET,
      protectedRoutes: ['/profile'],
      loginPath: '/login',
    }),
  ],
});
```

Left out, `url`, `projectSecret` and `projectId` default to the same names on `process.env`.

Remix gives middleware no client address, so the direct client IP joins the `X-Forwarded-For` chain only when something installs `clientAddress` on the request context. Otherwise the platform proxy's `X-Forwarded-For` is forwarded unchanged.

The middleware runs on every request and does three things in one pass:

1. **Proxies** `/__nextgen/*` requests to the auth backend. The project secret is attached as the bearer only on the `POST /projects/{project_id}/sessions/exchange` handoff, and never reaches the browser.
2. **Verifies** the session JWT via JWKS using the Web Crypto API and stores the result on the router context.
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `ZitadelLogin` returns after sign-in.

Compose it with your own middleware by listing both in the same `middleware` array.

### 2. Reading auth in an action or a component

In an action or loader, `ensureAuthenticated(context)` returns the verified session, so `session` needs no null check. It reads what the middleware already verified and makes no network call:

```ts
import { ensureAuthenticated } from '@zitadel/sdk-remix/server';

const { session } = ensureAuthenticated(context);
```

A signed-out visitor is redirected with `303` to `loginPath` (default: the `loginPath` of the middleware, else `/login`), with the page they asked for in `next`, so the sign-in page can return them there. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control or bidirectional control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId` (at most 128 characters and no control or bidirectional control character), such as `ensureAuthenticated(context, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose`, `accountName` or `teamId` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. When the session cannot be judged yet, it answers `503` and never redirects. `ensureUnauthenticated(context, { redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a visitor with a sign-in pending, an `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account` in the URL, stays on the page, and so does a signed-out visitor or one whose session cannot be judged. Use `getAuth(context)` in a component that receives the router context and only needs to read the state.

Read the signed-in user's own data with `getMe`. It resolves to `null` when nobody is signed in, and otherwise to an object with one method per read, such as `profile()`:

```ts
import { getMe } from '@zitadel/sdk-remix/server';

const me = await getMe(context);
const profile = me ? await me.profile() : null;
```

Forward only client-safe fields to the page, never the raw token. `protectedRoutes` redirects a signed-out request for a listed route to `loginPath`, with the requested path in `?next=`. If the backend cannot say whether a session is live, the route answers `503` instead of sending a signed-in user to the login page.

### 3. Render the login widget

Remix serves your client modules through its asset server. Allow the SDK's package and define `process.env.NODE_ENV` for the browser code, so the components load in the page:

```ts
import { createAssetServer } from 'remix/assets';

const nodeEnv = process.env.NODE_ENV ?? 'development';

export const assets = createAssetServer({
  // The rest of your configuration.
  allowPackages: ['remix', '@zitadel/sdk-remix'],
  scripts: {
    define: {
      'process.env.NODE_ENV': JSON.stringify(nodeEnv),
      'process.env.PUBLIC_ZITADEL_PROJECT_ID': JSON.stringify(process.env.PUBLIC_ZITADEL_PROJECT_ID ?? ''),
    },
  },
});
```

Import the components entry in your client entry. The import registers the custom elements in the browser:

```ts
import { configureZitadel } from '@zitadel/sdk-remix/components';

configureZitadel({
  projectId: process.env.PUBLIC_ZITADEL_PROJECT_ID ?? '',
  proxyPath: '/__nextgen',
});
```

`configureZitadel()` tells the widgets, the hooks, `signIn` and `signOut` which project to use. `zitadel project create --origin <origin> --public-prefix PUBLIC_` writes `PUBLIC_ZITADEL_PROJECT_ID` to `.env.local`. Render the components. They are the same five as in the other SDKs:

```tsx
import { ZitadelLogin } from "@zitadel/sdk-remix/components";

export function LoginPage() {
  return () => <ZitadelLogin postSignInUrl="/profile" />;
}
```

| Prop | Type | Default | Widgets | Description |
| --- | --- | --- | --- | --- |
| `purpose` | `ZitadelFlowPurpose` | `"login"` | Login | Older name of `flowPurpose`, still accepted. `flowPurpose` wins when both are set. |
| `flowPurpose` | `ZitadelFlowPurpose` | unset | Login | Screen to open: `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`. Also read from the `flow_purpose` query parameter. |
| `accountName` | `string` | unset | Login | Pre-fills the sign-in field, at most 254 characters and no control or bidirectional control characters. Never submitted or looked up. Also read from the `account_name` query parameter. |
| `teamId` | `string` | unset | Login | Scopes the sign-in to one team, at most 128 characters and no control or bidirectional control characters. Also read from the `team_id` query parameter. |
| `flowName` | `string` | unset | Login | Runs the flow definition with this `name`; unset runs the project's default flow for the purpose. |

`accountName`, `flowPurpose` and `teamId` start the sign-in the way the URL parameters of the same meaning do. The widget reads `account_name`, `flow_purpose` and `team_id` from the page's query string, as it reads `next`. A prop wins over the parameter of the same meaning, and an invalid parameter value is ignored. A `purpose` that is set, `login` included, wins over the `flow_purpose` query parameter; when it is unset, the parameter decides. Only `login` and `register` run on the default flow, and a purpose from the URL that the project has no flow for falls back to the page's own `purpose`. The widget sends `accountName` as the flow's `hint.login_name`, `flowPurpose` as its `purpose` and `teamId` as its `hint.team_id`, and pre-fills the identifier field. It never submits the account name for the visitor and never looks it up. An authorization request's own login hint takes precedence over `accountName`. `purpose` is the older name of `flowPurpose`; it still works, and `flowPurpose` wins when both are set.

**Security:** the account name is visible in the URL, in logs and in browser history. It carries no secret and the server never trusts it, so pass an address and never a password or token.

`ZitadelSession` renders the signed-in "signed in as" card with a sign-out button, and `ZitadelLogout` a sign-out control on its own. `ZitadelSignedIn` and `ZitadelSignedOut` show their content by session:

```tsx
<ZitadelSignedIn>
  <a href="/profile">Profile</a>
</ZitadelSignedIn>
<ZitadelSignedOut>
  <a href="/login">Sign in</a>
</ZitadelSignedOut>
```

The events of the widgets are optional callbacks: `onFlowStep`, `onFlowInput`, `onFlowComplete`, `onFlowRedirect` and `onFlowError` on `ZitadelLogin`, and `onSignout` and `onSessionError` on `ZitadelLogout` and `ZitadelSession`. Pass `locales={businessLocales}` to show work-email copy for a business audience.

A component that a route renders on the server writes the element and its attributes. The server markup also carries the `url` and `publishable-key` of a `project` handle (the key is browser-safe), the `flowPurpose`, `accountName` and `teamId` props, the `variant`, `theme`, `lang`, `heading` and `logoutLabel` props and the `suppressHeader`, `suppressPasswordToggle` and `forcePostSignInUrl` flags as attributes, in every SDK alike. An unset, empty or `null` `resumeFlowId`, `postSignInUrl` and `postSignOutUrl` write no attribute, a `false` flag writes none, and an empty `proxyPath` is written as `/`. The callbacks, `locales`, `ZitadelSignedIn` and `ZitadelSignedOut` run in the browser, so put them inside a `clientEntry` component.

The `proxyPath` of `configureZitadel()` must match the `proxyPath` option of the middleware, which is `/__nextgen` by default.

## Serving under a base path

If the app is served under a base path such as `/base`, serve the proxy under the base too: set `proxyPath` to `/base/__nextgen` in the middleware and in `configureZitadel`, and put the base in front of `protectedRoutes`, `loginPath` and the widgets' `postSignInUrl` and `postSignOutUrl`. The two `proxyPath` values must match.

Without a base path:

```ts
createZitadelMiddleware({
  protectedRoutes: ['/profile'],
  loginPath: '/login',
});
```

Under `/base`:

```ts
createZitadelMiddleware({
  proxyPath: '/base/__nextgen',
  protectedRoutes: ['/base/profile'],
  loginPath: '/base/login',
});

configureZitadel({ projectId: '<project id>', proxyPath: '/base/__nextgen' });
```

## Middleware options

An empty `url` or `projectSecret`, whether in the options or in the environment, counts as unset and falls back to the next source and then to the default (`http://localhost:8080` for `url`). `projectSecret` is a plain option of every server SDK. A route in `protectedRoutes` matches its page however the path is spelled, so `/Admin` and `/%61dmin` are protected like `/admin`.

| Option              | Type                 | Default              | Description                                                                                    |
| ------------------- | -------------------- | -------------------- | ---------------------------------------------------------------------------------------------- |
| `url`               | `string`             | `ZITADEL_URL` env    | Full URL of the Zitadel auth backend. A trailing slash is ignored.                             |
| `projectSecret`     | `string`             | `ZITADEL_PROJECT_SECRET` env | Project secret, sent as the bearer on the handoff exchange only (server-only)               |
| `projectId`         | `string`             | `ZITADEL_PROJECT_ID`, else `PUBLIC_ZITADEL_PROJECT_ID` env | The project this app signs its users in to. A session of any other project on the server reads as signed out and keeps its cookie; with no project, no session counts |
| `proxyPath`         | `string`             | `"/__nextgen"`       | Path prefix proxied to the auth backend                                                        |
| `protectedRoutes`   | `string[]`           | `[]`                 | Paths requiring a valid session. Trailing `*` matches sub-paths                                |
| `ignoredRoutes`     | `string[]`           | `[]`                 | Paths skipped entirely, with no JWT check. Trailing `*` matches sub-paths                      |
| `loginPath`         | `string`             | `"/login"`           | Where to redirect unauthenticated users                                                        |
| `signInOptions`     | `object`             | unset                | The `ensureAuthenticated()` options, for the redirect                                          |
| `allowedAlgorithms` | `string[]`           | `["RS256", "ES256"]` | JWT `alg` values to accept. Other algorithms are rejected before JWKS is fetched               |
| `allowedTokenTypes` | `string[]`           | `["JWT", "at+JWT"]`  | Accepted `typ` header values (case-insensitive). Set to `[]` to disable this check             |
| `clockSkewMs`       | `number`             | `5000`               | Clock skew tolerance in ms for `exp`, `nbf`, `iat`                                              |
| `jwksTimeoutMs`     | `number`             | `5000`               | Timeout in ms for JWKS endpoint requests                                                        |
| `proxyTimeoutMs`    | `number`             | `5000`               | Timeout in ms for upstream proxy requests                                                       |
| `audience`          | `string \| string[]` | not validated        | Expected `aud` claim value(s). When omitted, audience is not checked                           |

A signed-out request for a protected route is redirected with an absolute URL on the origin of the request, such as `https://app.example.com/login?next=%2Fadmin`. The proxy forwards a client's `x-forwarded-host` and `x-forwarded-proto` unchanged and sets them from the request only when the client sent none. It cannot tell a trusted CDN or load balancer from a client, and the server builds the OAuth issuer and the `Secure` decision for session cookies from those headers, so strip them at the edge when clients can reach the app directly.

## How JWT verification works

1. Bearer token from `Authorization` header is checked first; the app's session cookie, `__Host-zitadel_session_<projectId>` (`zitadel_session_<projectId>` over plain http to a loopback host), is the fallback
2. Tokens with an `alg` not in `allowedAlgorithms` (`RS256`, `ES256` by default) are rejected before any JWKS fetch
3. Tokens with a `typ` not in `allowedTokenTypes` are rejected immediately
4. The public key is fetched from `{url}/auth/keys` (JWKS) via the Web Crypto API, cached for 5 minutes per `kid`
5. The signature is verified **before** any claim checks
6. `iss` must be present and must equal `url`
7. `exp` must be present and in the future (with `clockSkewMs` tolerance); `nbf` and `iat` are validated when present
8. Opaque (non-JWT) tokens fall back to validation via `GET /projects/{project_id}/sessions/me`

## Testing

To test an app that uses this SDK end to end, against a real local Zitadel server, use [`@zitadel/testing`](https://github.com/zitadel/nextgen/tree/main/packages/testing#readme) ([guide](https://preview.zitadel.com/docs/guides/test-your-app)).

## Reading the session in components

`useSession` from `@zitadel/sdk-remix/components` is the Remix hook for the session. Remix components receive a `handle`, and the hook takes it as its first argument. It reads the session in the browser only.

Call the hook in the component's setup scope, with the `handle` the component receives, and read the result in the render function:

```tsx
import { useSession } from '@zitadel/sdk-remix/components';
import type { Handle } from 'remix/component';

export function AccountMenu(handle: Handle) {
  const session = useSession(handle);
  return () => (
    <a href={session.status === 'authenticated' ? '/profile' : '/login'}>
      {session.session?.display ?? session.session?.identifier ?? 'Sign in'}
    </a>
  );
}
```

`useSession(handle)` reads whether a user is signed in, and who, for an app's own UI. Use it for header navigation, account menus and other UI, where the stock `ZitadelSession` card is not enough. A route guard or loader is not a component: there, await `sessionStore().settled()` in the browser. The first component that uses it asks the server, with the same `GET /projects/{project_id}/sessions/me` read that the `ZitadelSession` card performs, and every component that uses the hook shares that one read, so a header, a menu and a profile link cause one request. The answer is kept for the rest of the page's life, so a component that mounts later reuses it instead of asking again; the store reads again on `refresh`, when another tab of the site signs in or out with the components or `signOut()`, when the Back button restores the page and once `configureZitadel()` supplies a missing project. A failed read is kept until one of these reads again. A mounted hook also reads again by itself when `configureZitadel()` stores a configuration for the first time, so a hook that showed `session.no_project` moves to its real answer, and it shows a sign-out by `signOut()` or the stock components at once.

The project and proxy path come from `configureZitadel()`, and the proxy path falls back to `/__nextgen`. Without any project id the snapshot is an `error` with the code `session.no_project`, which is a misconfiguration and not a signed-out visitor. Read the result by property access during render, as in `session.status`, so that it stays current; do not destructure it. The result holds the snapshot's fields and `refresh`:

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
import { signIn, signOut } from "@zitadel/sdk-remix/components";

signIn({ redirectTo: "/reports" });

await signOut({ redirectTo: "/" });
```

`signIn({ redirectTo, loginPath })` sends the browser to `loginPath`, which is `/login` unless you pass another, with `?next=<redirectTo>` when you pass `redirectTo`. `ZitadelLogin` on that page returns to the path after sign-in, if it has a `post-sign-in-url`. `loginPath` must be on your app's own origin, and includes your base path if the app has one, as in `/app/login`. `redirectTo` must be a path on your app's own origin, such as `/reports?tab=open`; anything else throws and nothing is navigated.

`signIn({ redirectTo, loginPath, accountName, flowPurpose, teamId })` also puts `accountName`, `flowPurpose` and `teamId` on the login URL as the `account_name`, `flow_purpose` and `team_id` query parameters, next to `next`. Omitted options add nothing. An invalid `flowPurpose`, `accountName` or `teamId` is refused with the error code `E_ZITADEL_NAVIGATION_REFUSED`, and nothing is navigated; the message never holds the account name. For example, `signIn({ accountName: "ada@example.com", flowPurpose: "register" })` goes to `/login?account_name=ada%40example.com&flow_purpose=register`.

`signOut({ redirectTo })` revokes the session in the project of `configureZitadel()`, and then navigates to `redirectTo` when you pass one. When it ends a session, it tells the other tabs of the site as `ZitadelLogout` does and fires `zitadel-signout` on `document`. A user who is already signed out counts as success and gets no event, unless the page still showed that user: then the event fires once. Unless `redirectTo` leaves the page, the session hooks and a mounted `ZitadelSession` or `ZitadelLogout` then show the user as signed out. `configureZitadel()` must have run on the page that calls `signOut`, not only on the login page, otherwise the promise rejects. If the server does not answer a request within 10 seconds, the promise rejects and nothing is navigated. A `redirectTo` that is not an http or https target is refused before the session is touched. Calls made at the same time share one request and only one fires the event.

## Reacting to sign-in and sign-out

Subscribing is a function too. `onSignedIn(callback)` and `onSignedOut(callback)` call your code when the user signs in or out while the page is open, and each returns the function that stops listening. They are not hooks and need no component.

```ts
import { onSignedIn, onSignedOut } from "@zitadel/sdk-remix/components";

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

## Reading the signed-in user in components

`useUser` from `@zitadel/sdk-remix/components` is the Remix hook for the signed-in user. It takes the component `handle` as its first argument, and it reads in the browser only.

`useUser(handle)` reads who is signed in, for an app's own UI that needs only the user. It is the user view of the session: it shares the read of `useSession(handle)` so a page that uses both causes one request, and it never carries a token. It keeps its answer for the rest of the page's life, as the session hook does, and it reads again whenever the session hook does. The result holds `status`, which is `loading`, `authenticated`, `unauthenticated` or `error`; `user`, the client-safe identity or `null`; `error`; `isRefreshing`; and `refresh()`, which reads the session again and updates every component that uses the hook. Read the result by property access during render, as in `user.status`, so that it stays current. `loading` means unknown and `error` means no answer yet, and neither means signed out.

```tsx
import { useUser } from '@zitadel/sdk-remix/components';
import type { Handle } from 'remix/component';

export function Greeting(handle: Handle) {
  const user = useUser(handle);
  return () =>
    user.status === 'authenticated' ? <p>Hello, {user.user?.display ?? user.user?.identifier}</p> : null;
}
```

## Changing the signed-in user's account in components

`useMyConsents` and the other `useMy*` hooks come from `@zitadel/sdk-remix/components`, and each takes the component `handle` as its first argument.

The `useMy*` hooks read the signed-in user's own data, and each one also returns the actions that change it. An action is a method beside `refresh` on the hook's result: `update(fields)` on `useMyProfile()`, `signOut(id)` on `useMySessions()`, `rename(id, name)` and `remove(id)` on `useMyPasskeys()`, `remove(id)` on `useMyConsents()`, and `remove(id)` on `useMyAccessTokens()`. A successful action reads the data again, so every component on the page that uses the hook shows the change. The actions run in the browser only, after `configureZitadel()` has run.

`remove(id, { authAttemptId? })` takes an optional auth attempt that your backend creates. Adding a passkey is not an action yet.

An action that fails throws an error with one of these error codes: `E_ZITADEL_ACTION_NO_PROJECT` when `configureZitadel()` has not run, `E_ZITADEL_ACTION_INVALID_ARGUMENT` when an argument is missing or wrong, `E_ZITADEL_ACTION_UNAUTHENTICATED` when nobody is signed in, `E_ZITADEL_ACTION_FAILED` when the server refuses the change or cannot be reached.

```tsx
import { on, type Handle } from 'remix/component';
import { useMyConsents } from '@zitadel/sdk-remix/components';

export function RevokeConsent(handle: Handle) {
  const consents = useMyConsents(handle);
  return () => (
    <button mix={on('click', () => void consents.remove('consent-1'))}>Revoke</button>
  );
}
```
