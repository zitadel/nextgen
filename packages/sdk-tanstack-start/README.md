# @zitadel/sdk-tanstack-start

TanStack Start request middleware and helpers for Zitadel.

## Installation

```bash
pnpm add @zitadel/sdk-tanstack-start@latest
```

## Requirements

Peer dependencies: `@tanstack/react-router >=1.170.7`, `@tanstack/react-start >=1.168.10`, `react >=18` and `react-dom >=18`.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Setup

### 1. Request middleware

Register a global request middleware in `src/start.ts` — the file TanStack Start
auto-loads as its server entry. It must export a `startInstance` from
`createStart`; wire the auth middleware via `requestMiddleware`. Having this
file opts the app out of TanStack Start's automatic CSRF protection for server
functions, so restore it with `createCsrfMiddleware` and list it before auth:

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
    protectedRoutes: ['/admin', '/dashboard*'],
    loginPath: '/login',
  }),
);

export const startInstance = createStart(() => ({
  requestMiddleware: [csrfMiddleware, authMiddleware],
}));
```

The middleware runs on every request and does three things in one pass:

1. **Proxies** `/__nextgen/*` requests to the auth backend. The project secret
   is attached as the bearer only on the `POST /projects/{project_id}/sessions/exchange` handoff, and
   never reaches the browser.
2. **Verifies** the session JWT via JWKS using the Web Crypto API and places the
   result on the request context as `zitadelAuth`, which server functions
   receive.
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `<zitadel-login>` returns after sign-in.

The proxy/verify/protect decision is also exported as the framework-agnostic
`handleZitadelRequest(request, options)` if you prefer to wire it into a custom
server entry.

### 2. Reading auth in a server function, and guarding a route

Server functions receive the request middleware's context, so read auth there
with `getAuth(context)`. A route's own `beforeLoad` context does **not** carry
it — and on client-side navigation `beforeLoad` runs in the browser, where no
request middleware ran at all. Guard a route by calling a server function from
`beforeLoad`; the call goes to the server on every navigation:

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

Never return `getAuth(context)` itself from a server function. Its `session`
carries the raw session token (`session.token`), and a server function's result
reaches browser scripts. Return only `userId` and other client-safe fields.

`protectedRoutes` alone only guards full document requests (a hard load or
reload), not client-side `<Link>` navigation. Nothing else redirects there: the
`ZitadelSession` card shows no one signed in and stays on the page, and it goes
to its `postSignOutUrl` only after its sign-out button is pressed. The
`beforeLoad` guard above keeps the route from rendering at all.

In a server function, `ensureAuthenticated(context)` returns the signed-in state, so `session` needs no null check:

```ts
import { createServerFn } from '@tanstack/react-start';
import { ensureAuthenticated } from '@zitadel/sdk-tanstack-start/server';

export const getReports = createServerFn().handler(({ context }) => {
  const { session } = ensureAuthenticated(context);
  return { userId: session.userId };
});
```

A signed-out visitor is redirected with `303` to `loginPath` (default: the `loginPath` of the middleware, else `/login`), with the page they asked for in `next`, so the sign-in page can return them there. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control or bidirectional control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId` (at most 128 characters and no control or bidirectional control character), such as `ensureAuthenticated(context, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose`, `accountName` or `teamId` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. When the session cannot be judged yet, it answers `503` and never redirects. The `503` reaches the browser when a client calls the server function over HTTP. A server-rendered page can await the server function in `beforeLoad` or a loader. Then TanStack Router answers `500` for the thrown `Response`, and a hard load shows an error page instead of `503`. The visitor is still never redirected and never sees the page. `ensureUnauthenticated(context, { redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a visitor with a sign-in pending, an `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account` in the URL, stays on the page, and so does a signed-out visitor or one whose session cannot be judged. Use `getAuth(context)` where you only need to read the state, such as to show or hide part of the page.

### 3. Render the login widget

Use the typed React wrappers from the `/components` entry. They are
`@zitadel/sdk-react`'s components, rendered on the client only: on the server and
during hydration they render nothing, and right after hydration they mount the
widget with every prop in place, so it never starts a flow with its defaults.
The `/client` entry only configures the SDK; it exports no components.

```tsx
import { ZitadelLogin } from '@zitadel/sdk-tanstack-start/components';
import { configureZitadel } from '@zitadel/sdk-tanstack-start/client';

const project = configureZitadel({ projectId: 'demo', proxyPath: '/__nextgen' });

export function LoginPage() {
  return <ZitadelLogin project={project} postSignInUrl="/admin" />;
}
```

`ZitadelSession` renders the signed-in "signed in as" card with a sign-out
button, and `ZitadelLogout` a sign-out control on its own:

```tsx
import { ZitadelSession } from '@zitadel/sdk-tanstack-start/components';

export function ProfilePage() {
  return <ZitadelSession project={project} postSignOutUrl="/login" />;
}
```

The widgets' events surface as optional callbacks: `onFlowStep`, `onFlowInput`,
`onFlowComplete`, `onFlowRedirect` and `onFlowError` on `ZitadelLogin`, and
`onSignout` on `ZitadelLogout` and `ZitadelSession`. Pass
`locales={businessLocales}` (also exported from `/components`) to show work-email copy
for a business audience.

`/components` also exports every type `@zitadel/sdk-react` does, so a callback can be
typed without installing `@zitadel/sdk-react`:

```tsx
import type { ZitadelFlowCompleteDetail } from '@zitadel/sdk-tanstack-start/components';

const onFlowComplete = (detail: ZitadelFlowCompleteDetail) => console.log(detail.redirect_uri);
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

`useSession` from `@zitadel/sdk-tanstack-start/components` is the hook that `sdk-react` exports, re-exported here by name together with `sessionStore` and the `ZitadelSession*` types. It reads the session in the browser only.

`useSession()` reads whether a user is signed in, and who, for an app's own UI. Use it for header navigation, account menus and other UI, where the stock `ZitadelSession` card is not enough. A route guard or loader is not a component: there, await `sessionStore().settled()` in the browser. It binds the framework's reactivity to `sessionStore`. The first component that uses it asks the server, with the same `GET /projects/{project_id}/sessions/me` read that the `ZitadelSession` card performs, and every component that uses the hook shares that one read, so a header, a menu and a profile link cause one request. The answer is kept for the rest of the page's life, so a component that mounts later reuses it instead of asking again; the store reads again on `refresh`, when another tab of the site signs in or out with the components or `signOut()`, when the Back button restores the page and once `configureZitadel()` supplies a missing project. A failed read is kept until one of these reads again. A mounted hook also reads again by itself when `configureZitadel()` stores a configuration for the first time, so a hook that showed `session.no_project` moves to its real answer, and it shows a sign-out by `signOut()` or the stock components at once.

```tsx
import { useSession } from '@zitadel/sdk-tanstack-start/components';

export function AccountMenu() {
  const { status, session } = useSession();
  if (status === 'loading') return null;
  if (status === 'error') return <span role="alert">Session unavailable</span>;
  return status === 'authenticated'
    ? <a href="/profile">{session?.display ?? session?.identifier ?? 'Account'}</a>
    : <a href="/login">Sign in</a>;
}
```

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

Reading the session is a hook, and doing something with it is a function. `signIn` and `signOut` are plain functions: call them from an event handler or any other code in the browser. They are not hooks and need no component. On a server `signIn` throws and `signOut` rejects. In a framework with server components, call them from a client component.

```ts
import { signIn, signOut } from "@zitadel/sdk-tanstack-start/components";

signIn({ redirectTo: "/reports" });

await signOut({ redirectTo: "/" });
```

`signIn({ redirectTo, loginPath })` sends the browser to `loginPath`, which is `/login` unless you pass another, with `?next=<redirectTo>` when you pass `redirectTo`. `ZitadelLogin` on that page returns to the path after sign-in, if it has a `postSignInUrl`. `loginPath` must be on your app's own origin, and includes your base path if the app has one, as in `/app/login`. `redirectTo` must be a path on your app's own origin, such as `/reports?tab=open`; anything else throws and nothing is navigated.

`signIn({ redirectTo, loginPath, accountName, flowPurpose, teamId })` also puts `accountName`, `flowPurpose` and `teamId` on the login URL as the `account_name`, `flow_purpose` and `team_id` query parameters, next to `next`. Omitted options add nothing. An invalid `flowPurpose`, `accountName` or `teamId` is refused with the error code `E_ZITADEL_NAVIGATION_REFUSED`, and nothing is navigated; the message never holds the account name. For example, `signIn({ accountName: "ada@example.com", flowPurpose: "register" })` goes to `/login?account_name=ada%40example.com&flow_purpose=register`.

`signOut({ redirectTo })` revokes the session in the project of `configureZitadel()`, and then navigates to `redirectTo` when you pass one. When it ends a session, it tells the other tabs of the site as `ZitadelLogout` does and fires `zitadel-signout` on `document`. A user who is already signed out counts as success and gets no event, unless the page still showed that user: then the event fires once. Unless `redirectTo` leaves the page, the session hooks and a mounted `ZitadelSession` or `ZitadelLogout` then show the user as signed out. `configureZitadel()` must have run on the page that calls `signOut`, not only on the login page, otherwise the promise rejects. If the server does not answer a request within 10 seconds, the promise rejects and nothing is navigated. A `redirectTo` that is not an http or https target is refused before the session is touched. Calls made at the same time share one request and only one fires the event.

## Reacting to sign-in and sign-out

Subscribing is a function too. `onSignedIn(callback)` and `onSignedOut(callback)` call your code when the user signs in or out while the page is open, and each returns the function that stops listening. They are not hooks and need no component.

```ts
import { onSignedIn, onSignedOut } from "@zitadel/sdk-tanstack-start/components";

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
import { ZitadelSignedIn, ZitadelSignedOut } from '@zitadel/sdk-tanstack-start/components';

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

`useUser` from `@zitadel/sdk-tanstack-start/components` is the hook that `sdk-react` exports, re-exported here by name.

`useUser()` reads who is signed in, for an app's own UI that needs only the user. It is the user view of the session: it shares the read of `useSession()` so a page that uses both causes one request, and it never carries a token. It keeps its answer for the rest of the page's life, as the session hook does, and it reads again whenever the session hook does. The result holds `status`, which is `loading`, `authenticated`, `unauthenticated` or `error`; `user`, the client-safe identity or `null`; `error`; `isRefreshing`; and `refresh()`, which reads the session again and updates every component that uses the hook. Call it in a component and read `status` and `user` from the result. `loading` means unknown and `error` means no answer yet, and neither means signed out.

```tsx
import { useUser } from '@zitadel/sdk-tanstack-start/components';

export function Greeting() {
  const { status, user } = useUser();
  return status === 'authenticated' ? <p>Hello, {user?.display ?? user?.identifier}</p> : null;
}
```
