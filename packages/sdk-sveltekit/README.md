# @zitadel/sdk-sveltekit

SvelteKit handle hook and helpers for Zitadel.

## Installation

```bash
pnpm add @zitadel/sdk-sveltekit@latest
```

## Requirements

Peer dependencies: `@sveltejs/kit ^3.0.0` and `svelte ^5.0.0`.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Setup

### 1. Server hook

Declare the three server-only settings in `src/env.ts`, so SvelteKit 3 serves
them from `$app/env/private`: from `.env.local` in dev, and from the platform's
environment in production. A missing one fails each request with an error naming it, and SvelteKit never
bundles them for the browser. An app that already has `src/env.ts` adds the
three entries to its own `defineEnvVars` call:

```ts
import { defineEnvVars } from '@sveltejs/kit/env';

export const variables = defineEnvVars({
  ZITADEL_URL: {},
  ZITADEL_PROJECT_SECRET: {},
  ZITADEL_PROJECT_ID: {},
});
```

Then create (or extend) `src/hooks.server.ts`:

```ts
import { ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET, ZITADEL_URL } from '$app/env/private';
import { createZitadelHandle } from '@zitadel/sdk-sveltekit/server';

export const handle = createZitadelHandle({
  url: ZITADEL_URL,
  projectSecret: ZITADEL_PROJECT_SECRET,
  projectId: ZITADEL_PROJECT_ID,
  protectedRoutes: ['/admin', '/dashboard*'],
  loginPath: '/login',
});
```

Left out, `url`, `projectSecret` and `projectId` default to the same names on
`process.env`, which SvelteKit never fills from `.env` files.

The hook runs on every request and does three things in one pass:

1. **Proxies** `/__nextgen/*` requests to the auth backend. The project secret
   is attached as the bearer only on the `POST /projects/{project_id}/sessions/exchange` handoff, and
   never reaches the browser.
2. **Verifies** the session JWT via JWKS using the Web Crypto API and writes the
   result to `event.locals.zitadelAuth`.
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `<zitadel-login>` returns after sign-in.

Compose it with your existing hooks via `sequence()`:

```ts
import { sequence } from '@sveltejs/kit/hooks';
import { createZitadelHandle } from '@zitadel/sdk-sveltekit/server';

export const handle = sequence(createZitadelHandle({ /* … */ }), myOtherHandle);
```

### 2. Type the auth locals

`@zitadel/sdk-sveltekit/server` augments `App.Locals` with `zitadelAuth`
automatically. Make sure your `src/app.d.ts` keeps the `App` namespace:

```ts
declare global {
  namespace App {
    // zitadelAuth is merged in by @zitadel/sdk-sveltekit
    interface Locals {}
  }
}

export {};
```

### 3. Reading auth in a load function or endpoint

```ts
import { ensureAuthenticated } from '@zitadel/sdk-sveltekit/server';

export const load = (event) => {
  const { session } = ensureAuthenticated(event);
  // Forward only client-safe fields to the page — never the raw token.
  return { identifier: session.identifier };
};
```

`ensureAuthenticated` returns the signed-in state, so `session` needs no null check. A signed-out visitor is redirected with `303` to `loginPath` (default: the `loginPath` of the middleware, else `/login`), with the page they asked for in `next`, so the sign-in page can return them there. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control or bidirectional control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId` (at most 128 characters and no control or bidirectional control character), such as `ensureAuthenticated(event, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose`, `accountName` or `teamId` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. When the session cannot be judged yet, it answers `503` and never redirects. Use `getAuth(event)` where you only need to read the state, such as to show or hide part of the page.

`protectedRoutes` guards full page loads (a direct visit or a reload): the hook
redirects before anything renders. Client-side navigation, such as following a
link to `/profile`, does not request the page from the server, so the hook does
not run, and nothing else redirects: the `ZitadelSession` card shows no one
signed in and stays on the page, and it goes to its `postSignOutUrl` only after
its sign-out button is pressed.

To keep a page from rendering at all without a session, guard it on the server
with a load like the one above in its `+page.server.ts`. SvelteKit fetches that
load's data from the server on client-side navigation too, so the redirect runs
before the page renders either way:

```ts
// src/routes/profile/+page.server.ts
import { ensureAuthenticated } from '@zitadel/sdk-sveltekit/server';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = (event) => {
  ensureAuthenticated(event);
};
```

`ensureUnauthenticated(event, { redirectTo })` is the mirror for a sign-in page. A signed-in visitor goes to `redirectTo` (default `/`). A visitor with a sign-in pending, an `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account` in the URL, stays on the page, and so does a signed-out visitor or one whose session cannot be judged.

A universal `+page.ts` load does not work for this: it runs in the browser on
client-side navigation, where the hook's `locals` are not available.

### 4. Render the login widget

Render `ZitadelLogin` from `@zitadel/sdk-sveltekit/components`. It re-exports the widgets of
`@zitadel/sdk-svelte`, so this one package is all the app installs.

```svelte
<script lang="ts">
  import { onMount } from 'svelte';
  import { ZitadelLogin, configureZitadel } from '@zitadel/sdk-sveltekit/components';

  const project = configureZitadel({ projectId: 'demo', proxyPath: '/__nextgen' });

  let mounted = $state(false);
  onMount(() => {
    mounted = true;
  });
</script>

{#if mounted}
  <ZitadelLogin {project} postSignInUrl="/admin" />
{/if}
```

The widget mounts on the client only: its config is set as element properties,
which server-rendered markup cannot carry, so it is created in the browser with
its config in place. `onMount` never runs during SSR, unlike the deprecated
`$app/environment` check, which warns on every dev render.

To read the project id from the environment, use Vite's
`import.meta.env.VITE_ZITADEL_PROJECT_ID`, which SvelteKit exposes to the
browser (`zitadel project create --public-prefix VITE_` writes it to `.env.local`).

`ZitadelSession` renders the signed-in "signed in as" card with a sign-out
button, and `ZitadelLogout` a sign-out control on its own. Mount them the same
way:

```svelte
{#if mounted}
  <ZitadelSession {project} postSignOutUrl="/login" />
{/if}
```

The widgets' events surface as optional callbacks: `onFlowStep`, `onFlowInput`,
`onFlowComplete`, `onFlowRedirect` and `onFlowError` on `ZitadelLogin`, and
`onSignout` on `ZitadelLogout` and `ZitadelSession`. Pass
`locales={businessLocales}` (exported from `@zitadel/sdk-sveltekit/components`) to show
work-email copy for a business audience.

## Serving under a base path

If the app is served under a base path such as `/base`, the framework rejects the proxy path `/__nextgen`, because it lies outside the base. Serve the proxy under the base instead: set `proxyPath` to `/base/__nextgen` in the `handle` hook and in `configureZitadel`, and put the base in front of `protectedRoutes`, `loginPath` and the widgets' `postSignInUrl` and `postSignOutUrl`. The two `proxyPath` values must match.

Without a base path:

```ts
createZitadelHandle({
  protectedRoutes: ['/admin'],
  loginPath: '/login',
});
```

Under `/base`:

```ts
createZitadelHandle({
  proxyPath: '/base/__nextgen',
  protectedRoutes: ['/base/admin'],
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
| `projectId`         | `string`             | `ZITADEL_PROJECT_ID`, else `VITE_ZITADEL_PROJECT_ID` env | The project this app signs its users in to. A session of any other project on the server reads as signed out and keeps its cookie; with no project, no session counts |
| `proxyPath`         | `string`             | `"/__nextgen"`       | Path prefix proxied to the auth backend                                                        |
| `protectedRoutes`   | `string[]`           | `[]`                 | Paths requiring a valid session. Trailing `*` matches sub-paths                                |
| `ignoredRoutes`     | `string[]`           | `[]`                 | Paths skipped entirely — no JWT check. Trailing `*` matches sub-paths                          |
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

`useSession` from `@zitadel/sdk-sveltekit/components` is the hook that `sdk-svelte` exports, re-exported here by name together with `sessionStore` and the `ZitadelSession*` types. It reads the session in the browser only.

`useSession()` reads whether a user is signed in, and who, for an app's own UI. Use it for header navigation, account menus and other UI, where the stock `ZitadelSession` card is not enough. A route guard or loader is not a component: there, await `sessionStore().settled()` in the browser. It binds the framework's reactivity to `sessionStore`. The first component that uses it asks the server, with the same `GET /projects/{project_id}/sessions/me` read that the `ZitadelSession` card performs, and every component that uses the hook shares that one read, so a header, a menu and a profile link cause one request. The answer is kept for the rest of the page's life, so a component that mounts later reuses it instead of asking again; the store reads again on `refresh`, when another tab of the site signs in or out with the components or `signOut()`, when the Back button restores the page and once `configureZitadel()` supplies a missing project. A failed read is kept until one of these reads again. A mounted hook also reads again by itself when `configureZitadel()` stores a configuration for the first time, so a hook that showed `session.no_project` moves to its real answer, and it shows a sign-out by `signOut()` or the stock components at once.

```svelte
<script lang="ts">
  import { useSession } from '@zitadel/sdk-sveltekit/components';

  const session = useSession();
</script>

{#if $session.status === 'loading'}
  <span></span>
{:else if $session.status === 'error'}
  <span role="alert">Session unavailable</span>
{:else if $session.status === 'authenticated'}
  <a href="/profile">{$session.session?.display ?? $session.session?.identifier ?? 'Account'}</a>
{:else}
  <a href="/login">Sign in</a>
{/if}
```

The hook returns a readable Svelte store of the result, so read it as `$session`; `refresh` is also on the store itself, as `session.refresh()`.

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
import { signIn, signOut } from "@zitadel/sdk-sveltekit/components";

signIn({ redirectTo: "/reports" });

await signOut({ redirectTo: "/" });
```

`signIn({ redirectTo, loginPath })` sends the browser to `loginPath`, which is `/login` unless you pass another, with `?next=<redirectTo>` when you pass `redirectTo`. `ZitadelLogin` on that page returns to the path after sign-in, if it has a `postSignInUrl`. `loginPath` must be on your app's own origin, and includes your base path if the app has one, as in `/app/login`. `redirectTo` must be a path on your app's own origin, such as `/reports?tab=open`; anything else throws and nothing is navigated.

`signIn({ redirectTo, loginPath, accountName, flowPurpose, teamId })` also puts `accountName`, `flowPurpose` and `teamId` on the login URL as the `account_name`, `flow_purpose` and `team_id` query parameters, next to `next`. Omitted options add nothing. An invalid `flowPurpose`, `accountName` or `teamId` is refused with the error code `E_ZITADEL_NAVIGATION_REFUSED`, and nothing is navigated; the message never holds the account name. For example, `signIn({ accountName: "ada@example.com", flowPurpose: "register" })` goes to `/login?account_name=ada%40example.com&flow_purpose=register`.

`signOut({ redirectTo })` revokes the session in the project of `configureZitadel()`, and then navigates to `redirectTo` when you pass one. When it ends a session, it tells the other tabs of the site as `ZitadelLogout` does and fires `zitadel-signout` on `document`. A user who is already signed out counts as success and gets no event, unless the page still showed that user: then the event fires once. Unless `redirectTo` leaves the page, the session hooks and a mounted `ZitadelSession` or `ZitadelLogout` then show the user as signed out. `configureZitadel()` must have run on the page that calls `signOut`, not only on the login page, otherwise the promise rejects. If the server does not answer a request within 10 seconds, the promise rejects and nothing is navigated. A `redirectTo` that is not an http or https target is refused before the session is touched. Calls made at the same time share one request and only one fires the event.

## Reacting to sign-in and sign-out

Subscribing is a function too. `onSignedIn(callback)` and `onSignedOut(callback)` call your code when the user signs in or out while the page is open, and each returns the function that stops listening. They are not hooks and need no component.

```ts
import { onSignedIn, onSignedOut } from "@zitadel/sdk-sveltekit/components";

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

```svelte
<script lang="ts">
  import { ZitadelSignedIn, ZitadelSignedOut } from '@zitadel/sdk-sveltekit/components';
</script>

<ZitadelSignedIn>
  <a href="/profile">Profile</a>
</ZitadelSignedIn>
<ZitadelSignedOut>
  <a href="/login">Sign in</a>
</ZitadelSignedOut>
```

They read the same session as `useSession()`. Neither shows anything on the server, while the session is loading or when the first read failed. To render those states, use `useSession()`. A session that is revoked elsewhere shows after `refresh()` or a reload.

They are for display only and are not access control. Do not put private data inside them, and protect pages and data on the server.

Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page.

Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.

## Reading the signed-in user in components

`useUser` from `@zitadel/sdk-sveltekit/components` is the hook that `sdk-svelte` exports, re-exported here by name.

`useUser()` reads who is signed in, for an app's own UI that needs only the user. It is the user view of the session: it shares the read of `useSession()` so a page that uses both causes one request, and it never carries a token. It keeps its answer for the rest of the page's life, as the session hook does, and it reads again whenever the session hook does. The result holds `status`, which is `loading`, `authenticated`, `unauthenticated` or `error`; `user`, the client-safe identity or `null`; `error`; `isRefreshing`; and `refresh()`, which reads the session again and updates every component that uses the hook. It returns a readable Svelte store of the result, so read it as `$user`; `refresh` is also on the store itself, as `user.refresh()`. `loading` means unknown and `error` means no answer yet, and neither means signed out.

```svelte
<script lang="ts">
  import { useUser } from '@zitadel/sdk-sveltekit/components';

  const user = useUser();
</script>

{#if $user.status === 'authenticated'}
  <p>Hello, {$user.user?.display ?? $user.user?.identifier}</p>
{/if}
```
