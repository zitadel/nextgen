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

Peer dependencies: `@qwik.dev/core` and `@qwik.dev/router`, both `^2.0.0-rc.6`.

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
   is attached as the bearer only on the `POST /projects/{project_id}/sessions/exchange` handoff, and
   never reaches the browser.
2. **Verifies** the session JWT via JWKS using the Web Crypto API and stores the
   result on `requestEvent.sharedMap`.
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `<zitadel-login>` returns after sign-in.

Qwik Router serves a page at its path with a trailing slash by default
(`trailingSlash: true`), and answers `/login` with a 301 redirect to `/login/`
that keeps the query string. Set `loginPath: '/login/'`, and end
`postSignOutUrl` in a slash too, to skip that extra redirect.

To run alongside your own `onRequest`, export an array — Qwik Router runs them in
order:

```ts
export const onRequest = [createZitadelOnRequest({ /* … */ }), myOnRequest];
```

### 2. Reading auth in a loader, action, or endpoint

```ts
import { routeLoader$ } from '@qwik.dev/router';
import { ensureAuthenticated } from '@zitadel/sdk-qwik-router/server';

export const useAuthLoader = routeLoader$((ev) => {
  const { session } = ensureAuthenticated(ev);
  return { userId: session.userId };
});
```

`ensureAuthenticated` returns the signed-in state, so `session` needs no null check. A signed-out visitor is redirected with `303` to `loginPath` (default: the `loginPath` of the middleware, else `/login`), with the page they asked for in `next`, so the sign-in page can return them there. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control or bidirectional control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId` (at most 128 characters and no control or bidirectional control character), such as `ensureAuthenticated(ev, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose`, `accountName` or `teamId` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. When the session cannot be judged yet, it answers `503` and never redirects. Use `getAuth(ev)` where you only need to read the state. `ensureUnauthenticated(ev, { redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a visitor with a sign-in pending, an `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account` in the URL, stays on the page, and so does a signed-out visitor or one whose session cannot be judged.

`protectedRoutes` guards full page loads (a direct visit or a reload): the
handler redirects before anything renders. Do not rely on it for client-side
`<Link>` navigation, which does not load the page from the server. Nothing else
redirects there: the `ZitadelSession` card shows no one signed in and stays on
the page, and it goes to its `postSignOutUrl` only after its sign-out button is
pressed.

To keep a route from rendering at all without a session, export a loader like
the one above from the route itself. Qwik Router runs a route's `routeLoader$` on
the server for a `<Link>` navigation too, so its guard sends the visitor to
`/login` before the route renders:

```tsx
// src/routes/profile/index.tsx
import { component$ } from '@qwik.dev/core';
import { routeLoader$ } from '@qwik.dev/router';
import { ensureAuthenticated } from '@zitadel/sdk-qwik-router/server';

export const useSessionState = routeLoader$((ev) => {
  const { session } = ensureAuthenticated(ev);
  return { userId: session.userId };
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
  return <ZitadelLogin project={project} postSignInUrl="/admin" />;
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

## Serving under a base path

If the app is served under a base path such as `/base`, the framework rejects the proxy path `/__nextgen`, because it lies outside the base. Serve the proxy under the base instead: set `proxyPath` to `/base/__nextgen` in the request handler and in `configureZitadel`, and put the base in front of `protectedRoutes`, `loginPath` and the widgets' `postSignInUrl` and `postSignOutUrl`. The two `proxyPath` values must match.

Without a base path:

```ts
createZitadelOnRequest({
  protectedRoutes: ['/admin'],
  loginPath: '/login',
});
```

Under `/base`:

```ts
createZitadelOnRequest({
  proxyPath: '/base/__nextgen',
  protectedRoutes: ['/base/admin'],
  loginPath: '/base/login',
});

configureZitadel({ projectId: '<project id>', proxyPath: '/base/__nextgen' });
```

## Handler options

An empty `url` or `projectSecret`, whether in the options or in the environment, counts as unset and falls back to the next source and then to the default (`http://localhost:8080` for `url`). `projectSecret` is a plain option of every server SDK. A route in `protectedRoutes` matches its page however the path is spelled, so `/Admin` and `/%61dmin` are protected like `/admin`.

| Option              | Type                 | Default                      | Description                                                          |
| ------------------- | -------------------- | ---------------------------- | -------------------------------------------------------------------- |
| `url`               | `string`             | `ZITADEL_URL` env            | Full URL of the Zitadel auth backend. A trailing slash is ignored.   |
| `projectSecret`     | `string`             | `ZITADEL_PROJECT_SECRET` env | Project secret, sent as the bearer on the handoff exchange only           |
| `projectId`         | `string`             | `ZITADEL_PROJECT_ID`, else `PUBLIC_ZITADEL_PROJECT_ID` env | The project this app signs its users in to. A session of any other project on the server reads as signed out and keeps its cookie; with no project, no session counts |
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

A signed-out request for a protected route is redirected with an absolute URL on the origin of the request, such as `https://app.example.com/login?next=%2Fadmin`, as in every server SDK. The proxy forwards a client's `x-forwarded-host` and `x-forwarded-proto` unchanged and sets them from the request only when the client sent none. It cannot tell a trusted CDN or load balancer from a client, and the server builds the OAuth issuer and the `Secure` decision for session cookies from those headers, so strip them at the edge when clients can reach the app directly.

## Testing

To test an app that uses this SDK end to end, against a real local Zitadel server, use [`@zitadel/testing`](https://github.com/zitadel/nextgen/tree/main/packages/testing#readme) ([guide](https://preview.zitadel.com/docs/guides/test-your-app)).

## Reading the session in components

`useSession` from `@zitadel/sdk-qwik-router/components` is the hook that `sdk-qwik` exports, re-exported here by name together with `sessionStore` and the `ZitadelSession*` types. It reads the session in the browser only.

`useSession()` reads whether a user is signed in, and who, for an app's own UI. Use it for header navigation, account menus and other UI, where the stock `ZitadelSession` card is not enough. A route guard or loader is not a component: there, await `sessionStore().settled()` in the browser. It binds the framework's reactivity to `sessionStore`. The first component that uses it asks the server, with the same `GET /projects/{project_id}/sessions/me` read that the `ZitadelSession` card performs, and every component that uses the hook shares that one read, so a header, a menu and a profile link cause one request. The answer is kept for the rest of the page's life, so a component that mounts later reuses it instead of asking again; the store reads again on `refresh`, when another tab of the site signs in or out with the components or `signOut()`, when the Back button restores the page and once `configureZitadel()` supplies a missing project. A failed read is kept until one of these reads again. A mounted hook also reads again by itself when `configureZitadel()` stores a configuration for the first time, so a hook that showed `session.no_project` moves to its real answer, and it shows a sign-out by `signOut()` or the stock components at once.

```tsx
import { component$, useVisibleTask$ } from '@qwik.dev/core';
import { configureZitadel } from '@zitadel/sdk-qwik-router/client';
import { useSession } from '@zitadel/sdk-qwik-router/components';

export const AccountMenu = component$(() => {
  useVisibleTask$(
    () => {
      configureZitadel({ projectId: import.meta.env.PUBLIC_ZITADEL_PROJECT_ID, proxyPath: '/__nextgen' });
    },
    { strategy: 'document-ready' },
  );
  const session = useSession();
  if (session.status === 'loading') return null;
  if (session.status === 'error') return <span role="alert">Session unavailable</span>;
  return session.status === 'authenticated'
    ? <a href="/profile">{session.session?.display ?? session.session?.identifier ?? 'Account'}</a>
    : <a href="/login">Sign in</a>;
});
```

The result is a Qwik store: read its fields in the component's JSX or in a `track` call, and do not destructure the result before the JSX, because a copied value no longer updates. `refresh` is a QRL, so it is serializable and callable from other QRLs and event handlers.

The project and proxy path come from `configureZitadel()`, and the proxy path falls back to `/__nextgen`. Without any project id the snapshot is an `error` with the code `session.no_project`, which is a misconfiguration and not a signed-out visitor. It reads the project that `configureZitadel()` set up in this browser page; in Qwik Router, a resumed page runs no module-scope code in the browser, so call `configureZitadel()` inside a `useVisibleTask$` with `{ strategy: "document-ready" }` in the component that renders the header; the hook reads again once that call runs. The result holds the snapshot's fields and `refresh`:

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
import { signIn, signOut } from "@zitadel/sdk-qwik-router/components";

signIn({ redirectTo: "/reports" });

await signOut({ redirectTo: "/" });
```

`signIn({ redirectTo, loginPath })` sends the browser to `loginPath`, which is `/login` unless you pass another, with `?next=<redirectTo>` when you pass `redirectTo`. `ZitadelLogin` on that page returns to the path after sign-in, if it has a `postSignInUrl`. `loginPath` must be on your app's own origin, and includes your base path if the app has one, as in `/app/login`. `redirectTo` must be a path on your app's own origin, such as `/reports?tab=open`; anything else throws and nothing is navigated.

`signIn({ redirectTo, loginPath, accountName, flowPurpose, teamId })` also puts `accountName`, `flowPurpose` and `teamId` on the login URL as the `account_name`, `flow_purpose` and `team_id` query parameters, next to `next`. Omitted options add nothing. An invalid `flowPurpose`, `accountName` or `teamId` is refused with the error code `E_ZITADEL_NAVIGATION_REFUSED`, and nothing is navigated; the message never holds the account name. For example, `signIn({ accountName: "ada@example.com", flowPurpose: "register" })` goes to `/login?account_name=ada%40example.com&flow_purpose=register`.

`signOut({ redirectTo })` revokes the session in the project of `configureZitadel()`, and then navigates to `redirectTo` when you pass one. When it ends a session, it tells the other tabs of the site as `ZitadelLogout` does and fires `zitadel-signout` on `document`. A user who is already signed out counts as success and gets no event, unless the page still showed that user: then the event fires once. Unless `redirectTo` leaves the page, the session hooks and a mounted `ZitadelSession` or `ZitadelLogout` then show the user as signed out. `configureZitadel()` must have run on the page that calls `signOut`, not only on the login page, otherwise the promise rejects. If the server does not answer a request within 10 seconds, the promise rejects and nothing is navigated. A `redirectTo` that is not an http or https target is refused before the session is touched. Calls made at the same time share one request and only one fires the event.

## Reacting to sign-in and sign-out

Subscribing is a function too. `onSignedIn(callback)` and `onSignedOut(callback)` call your code when the user signs in or out while the page is open, and each returns the function that stops listening. They are not hooks and need no component.

```ts
import { onSignedIn, onSignedOut } from "@zitadel/sdk-qwik-router/components";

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
import { component$ } from '@qwik.dev/core';
import { ZitadelSignedIn, ZitadelSignedOut } from '@zitadel/sdk-qwik-router/components';

export const Header = component$(() => (
  <>
    <ZitadelSignedIn>
      <a href="/profile">Profile</a>
    </ZitadelSignedIn>
    <ZitadelSignedOut>
      <a href="/login">Sign in</a>
    </ZitadelSignedOut>
  </>
));
```

They read the same session as `useSession()`. Neither shows anything on the server, while the session is loading or when the first read failed. To render those states, use `useSession()`. A session that is revoked elsewhere shows after `refresh()` or a reload.

They are for display only and are not access control. Do not put private data inside them, and protect pages and data on the server.

Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page.

Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.

Do not put a `<Slot />` inside either component: Qwik writes the slotted content into the page source while it is not shown, and a slotted table row is visible there.

Qwik renders the component that you write them in again in the browser, so that component must not need a value that exists only on the server, such as one from `useServerData`.

Do not pass them to another component in a prop: Qwik cannot serialize them, and the server render fails. A `<Slot />` in that component works.

On a server-rendered page, Qwik adds a hidden `<script>` element next to each of them, so sibling styles such as `:first-child`, `:last-child` and `:nth-child` count it.

## Reading the signed-in user in components

`useUser` from `@zitadel/sdk-qwik-router/components` is the hook that `sdk-qwik` exports, re-exported here by name.

`useUser()` reads who is signed in, for an app's own UI that needs only the user. It is the user view of the session: it shares the read of `useSession()` so a page that uses both causes one request, and it never carries a token. It keeps its answer for the rest of the page's life, as the session hook does, and it reads again whenever the session hook does. The result holds `status`, which is `loading`, `authenticated`, `unauthenticated` or `error`; `user`, the client-safe identity or `null`; `error`; `isRefreshing`; and `refresh()`, which reads the session again and updates every component that uses the hook. The result is a Qwik store, so read its fields in the component's JSX and do not destructure it before the JSX. `loading` means unknown and `error` means no answer yet, and neither means signed out.

```tsx
import { component$ } from '@qwik.dev/core';
import { useUser } from '@zitadel/sdk-qwik-router/components';

export const Greeting = component$(() => {
  const user = useUser();
  return user.status === 'authenticated' ? <p>Hello, {user.user?.display ?? user.user?.identifier}</p> : null;
});
```
