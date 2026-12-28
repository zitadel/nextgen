# @zitadel/sdk-astro

Astro middleware and helpers for Zitadel.

## Installation

```bash
pnpm add @zitadel/sdk-astro@latest
```

## Requirements

Peer dependencies: `astro ^5.0.0 || ^6.0.0 || ^7.0.0`.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Setup

The app renders pages on demand: set `output: "server"` and an adapter in `astro.config.mjs`, or mark the pages that need a session with `export const prerender = false`. A page that Astro renders at build has no request, so the middleware passes it untouched.

### 1. Server middleware

Declare the three server-only settings in `astro.config.mjs`, so Astro serves them from `astro:env/server`: from `.env.local` in dev, and from the platform's environment in production. An app that already has an `env` block adds the three entries to it:

```js
import { defineConfig, envField } from 'astro/config';

export default defineConfig({
  output: 'server',
  env: {
    schema: {
      ZITADEL_URL: envField.string({ context: 'server', access: 'secret' }),
      ZITADEL_PROJECT_SECRET: envField.string({ context: 'server', access: 'secret' }),
      ZITADEL_PROJECT_ID: envField.string({ context: 'server', access: 'secret' }),
    },
  },
});
```

Then create (or extend) `src/middleware.ts`:

```ts
import { ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET, ZITADEL_URL } from 'astro:env/server';
import { createZitadelMiddleware } from '@zitadel/sdk-astro/server';

export const onRequest = createZitadelMiddleware({
  url: ZITADEL_URL,
  projectSecret: ZITADEL_PROJECT_SECRET,
  projectId: ZITADEL_PROJECT_ID,
  protectedRoutes: ['/admin', '/dashboard*'],
  loginPath: '/login',
});
```

Left out, `url`, `projectSecret` and `projectId` default to the same names on `process.env`, which Astro never fills from `.env` files.

The middleware runs on every request and does three things in one pass:

1. **Proxies** `/__nextgen/*` requests to the auth backend. The project secret is attached as the bearer only on the `POST /projects/{project_id}/sessions/exchange` handoff, and never reaches the browser.
2. **Verifies** the session JWT via JWKS using the Web Crypto API and writes the result to `context.locals.zitadelAuth`.
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `<zitadel-login>` returns after sign-in.

Compose it with your existing middleware via `sequence()`:

```ts
import { sequence } from 'astro:middleware';
import { createZitadelMiddleware } from '@zitadel/sdk-astro/server';

export const onRequest = sequence(createZitadelMiddleware({ /* … */ }), myOtherMiddleware);
```

The proxy path has no page, so Astro answers it from its 404 route, and the middleware takes the request there. Keep that route on demand: do not add `export const prerender = true` to `src/pages/404.astro`, because a prerendered 404 page leaves the middleware nothing to run on and `/__nextgen/*` answers 404.

### 2. Type the auth locals

`@zitadel/sdk-astro/server` augments `App.Locals` with `zitadelAuth` automatically. Make sure `src/env.d.ts` keeps the Astro client types:

```ts
/// <reference types="astro/client" />
```

### 3. Reading auth in a page or endpoint

```astro
---
import { ensureAuthenticated } from '@zitadel/sdk-astro/server';

const guard = ensureAuthenticated(Astro);
if ("redirect" in guard) {
  return guard.redirect;
}
---
<p>Signed in as {guard.session.identifier}</p>
```

`ensureAuthenticated(Astro)` guards a page or endpoint. Astro cannot throw a redirect out of a page, so the function returns `{ redirect }` instead of the signed-in state. That field holds the response for a signed-out visitor, which goes to `loginPath` (default: the `loginPath` of the middleware, else `/login`) with the page they asked for in `next`, and also the response for a session that cannot be judged yet, which answers `503` and never redirects. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control or bidirectional control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId` (at most 128 characters and no control or bidirectional control character), such as `ensureAuthenticated(Astro, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose`, `accountName` or `teamId` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. Return `guard.redirect` when it is present; otherwise `guard` is the signed-in state, so `session` needs no null check. Keep `getAuth(Astro)` for reading the state without stopping the request.

`ensureUnauthenticated(Astro, { redirectTo })` is the mirror for a sign-in page. It returns `{ redirect }` for a signed-in visitor, which goes to `redirectTo` (default `/`), and `undefined` otherwise. A visitor with a sign-in pending, an `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account` in the URL, stays on the page, and so does a signed-out visitor or one whose session cannot be judged.

`protectedRoutes` guards every request the middleware sees, which on Astro is every on-demand page load, including a view-transition navigation, because Astro fetches the next page from the server. A prerendered page is served without a session check, so a page in `protectedRoutes` must render on demand. The build fails for a prerendered one.

Pass only client-safe fields from `getAuth()` to an island: island props are serialized into the page, and the result of `getAuth()` carries the session token.

### 4. Render the login widget

The widgets are the `<zitadel-login>`, `<zitadel-logout>` and `<zitadel-session>` custom elements, and `@zitadel/sdk-astro/components` registers them in the browser. Use them as plain tags in an `.astro` page and configure them in a page `<script>`, which Astro bundles and runs once per page:

```astro
---
// src/pages/login.astro
export const prerender = false;
---
<zitadel-login post-sign-in-url="/admin"></zitadel-login>

<script>
  import { configureZitadel } from '@zitadel/sdk-astro/components';

  const project = configureZitadel({
    projectId: import.meta.env.PUBLIC_ZITADEL_PROJECT_ID,
    proxyPath: '/__nextgen',
  });
  const login = document.querySelector('zitadel-login');
  if (login) {
    login.project = project;
  }
</script>
```

To read the project id from the environment, use `import.meta.env.PUBLIC_ZITADEL_PROJECT_ID`, which Astro exposes to the browser (`zitadel project create --origin http://localhost:4321 --public-prefix PUBLIC_` writes it to `.env.local`).

`<zitadel-session>` renders the signed-in "signed in as" card with a sign-out button, and `<zitadel-logout>` a sign-out control on its own. Give them `project` the same way. The widgets fire DOM events, `zitadel-flow-step`, `zitadel-flow-input`, `zitadel-flow-complete`, `zitadel-flow-redirect`, `zitadel-flow-error` and `zitadel-signout`, which a page listens for with `addEventListener`. Set `login.locales = businessLocales` (exported from `@zitadel/sdk-astro/components`) to show work-email copy for a business audience.

## Serving under a base path

If the app is served under a base path such as `/base`, serve the proxy under the base too: set `proxyPath` to `/base/__nextgen` in the middleware and in `configureZitadel`, and put the base in front of `protectedRoutes`, `loginPath` and the widgets' `post-sign-in-url` and `post-sign-out-url`. The two `proxyPath` values must match.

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

## No hooks

Astro has no component lifecycle that a hook could attach to, so this SDK has no `useSession`, `useUser` or `useMy*`, and no wrapper components such as `ZitadelLogin` or `ZitadelSignedIn`. You write the elements as plain tags. Every other SDK reads the same state, and this SDK gives it to you in the places where Astro runs code:

- On the server, in a page, endpoint or action, read the session with `getAuth(Astro)` and the signed-in user's own data with `await getMe(Astro)`. Show or hide markup with a plain `{auth.isAuthenticated && …}`.
- In the browser, in a `<script>` or any island, read `sessionStore()` and `userStore()` from `@zitadel/sdk-astro/components`. They are the shared stores that the hooks of the other SDKs bind to. They hold one read for the whole page: every `<script>` and island that calls `sessionStore()` gets the same store, so two separate components share one request and one answer, and a sign-in or sign-out in one place shows in all of them.

```astro
<span id="who"></span>

<script>
  import { sessionStore } from '@zitadel/sdk-astro/components';

  const who = document.querySelector('#who');
  sessionStore().subscribe((snapshot) => {
    if (who) {
      who.textContent = snapshot.session?.display ?? '';
    }
  });
</script>
```

The snapshot has `status` (`loading`, `authenticated`, `unauthenticated` or `error`), `session`, `error`, `isRefreshing` and `refresh()`, as in every SDK. Treat `loading` as unknown, not as signed out, and do not redirect on `error`.

A page that manages the user's own profile reads it on the server with `getMe(Astro)` and renders it, or mounts an island of a UI framework (React, Vue, Svelte, Solid) that uses that SDK's `useMyProfile`. The two work together: they read the same session.

## Signing in and signing out

`signIn` and `signOut` are plain functions: call them from an event handler or any other code in the browser. They are not hooks and need no component. On a server `signIn` throws and `signOut` rejects.

```ts
import { signIn, signOut } from "@zitadel/sdk-astro/components";

signIn({ redirectTo: "/reports" });

await signOut({ redirectTo: "/" });
```

`signIn({ redirectTo, loginPath })` sends the browser to `loginPath`, which is `/login` unless you pass another, with `?next=<redirectTo>` when you pass `redirectTo`. `<zitadel-login>` on that page returns to the path after sign-in, if it has a `post-sign-in-url`. `loginPath` must be on your app's own origin, and includes your base path if the app has one, as in `/app/login`. `redirectTo` must be a path on your app's own origin, such as `/reports?tab=open`; anything else throws and nothing is navigated.

`signIn({ redirectTo, loginPath, accountName, flowPurpose, teamId })` also puts `accountName`, `flowPurpose` and `teamId` on the login URL as the `account_name`, `flow_purpose` and `team_id` query parameters, next to `next`. Omitted options add nothing. An invalid `flowPurpose`, `accountName` or `teamId` is refused with the error code `E_ZITADEL_NAVIGATION_REFUSED`, and nothing is navigated; the message never holds the account name. For example, `signIn({ accountName: "ada@example.com", flowPurpose: "register" })` goes to `/login?account_name=ada%40example.com&flow_purpose=register`.

`signOut({ redirectTo })` revokes the session in the project of `configureZitadel()`, and then navigates to `redirectTo` when you pass one. When it ends a session, it tells the other tabs of the site as `<zitadel-logout>` does and fires `zitadel-signout` on `document`. A user who is already signed out counts as success and gets no event, unless the page still showed that user: then the event fires once. Unless `redirectTo` leaves the page, the session stores and any mounted `<zitadel-session>` or `<zitadel-logout>` then show the user as signed out. `configureZitadel()` must have run on the page that calls `signOut`, not only on the login page, otherwise the promise rejects. If the server does not answer a request within 10 seconds, the promise rejects and nothing is navigated. A `redirectTo` that is not an http or https target is refused before the session is touched. Calls made at the same time share one request and only one fires the event.

## Reacting to sign-in and sign-out

Subscribing is a function too. `onSignedIn(callback)` and `onSignedOut(callback)` call your code when the user signs in or out while the page is open, and each returns the function that stops listening. They are not hooks and need no component.

```ts
import { onSignedIn, onSignedOut } from "@zitadel/sdk-astro/components";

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
