# @zitadel/sdk-nuxt

Nuxt module, Nitro middleware, and helpers for Zitadel.

## Installation

```bash
pnpm add @zitadel/sdk-nuxt@latest
```

There are two ways to wire the SDK. **The module is the recommended
path**; the direct-middleware surface remains
for hand-rolled setups.

## Requirements

Peer dependencies: `nuxt >=4` and `h3 ^1.15.0`, the h3 line Nuxt 4 runs on. h3 2 is not supported.

The Nitro middleware reads the request and writes the response only through h3's accessors (`getRequestHeaders`, `getRequestIP`, `setResponseHeader` and the like), never `event.node`, and reads a proxied request body through the web `Request`. It is tested on Node and inside the `edge-runtime` VM over a web-style h3 event. It has not been deployed to a Cloudflare, Vercel Edge or other edge Nitro preset, and h3 1.x still builds its event on a Node-shaped shim there. On a preset that reports no connection address, `X-Forwarded-For` is left as the proxy chain it received, with the address added only when the runtime provides it (`event.context.clientAddress` or the socket).

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Surface 1 — the Nuxt module (recommended, CLI-scaffolded)

Register the module under the `zitadel` config key:

```ts
export default defineNuxtConfig({
  modules: ['@zitadel/sdk-nuxt/module'],
  zitadel: {
    protectedRoutes: ['/admin', '/dashboard*'],
    loginPath: '/login',
  },
});
```

The module registers the Nitro server middleware, the auth plugin (which
seeds server-side auth state, hydrates it on the client, and calls
`configureZitadel()` from runtime config), and auto-imports the
composables — no `server/middleware/auth.ts`, no manual plugin.

It takes three settings. Nuxt itself loads only `.env`; `zitadel project create`
writes all three to `.env.local`, and you register the module in `nuxt.config.ts`.
`nuxt dev` reads them from the environment, or from `.env.local` when the
environment has none:

| Variable | Sets | Without it |
| --- | --- | --- |
| `ZITADEL_URL` | the backend URL, unless `zitadel.url` or `NUXT_ZITADEL_URL` sets it | `http://localhost:8080` |
| `NUXT_PUBLIC_ZITADEL_PROJECT_ID` | `runtimeConfig.public.zitadelProjectId`, unless `nuxt.config.ts` sets it | the plugin skips `configureZitadel()`, `useZitadelProject()` returns `null`, and the login widget cannot initialize |
| `ZITADEL_PROJECT_SECRET` | the server-only secret, unless `NUXT_ZITADEL_PROJECT_SECRET` sets it | sign-in cannot finish: the session exchange has no credential |

The backend URL and the project secret default to `ZITADEL_URL` and
`ZITADEL_PROJECT_SECRET` from the server environment; set `zitadel.url` or the
`NUXT_ZITADEL_*` variables only to override. A built server reads `ZITADEL_URL`
and `ZITADEL_PROJECT_SECRET` from its own
runtime environment when it starts, and takes `NUXT_ZITADEL_URL` and
`NUXT_ZITADEL_PROJECT_SECRET` ahead of them, so one build runs against any
backend. `nuxt build` never copies the URL or the secret from its environment
or from `.env.local` into `.output/`, so the secret exists only where the
server runs; `.env.local` is not read by a built server. A `zitadel.url` in
`nuxt.config.ts` is the exception: you wrote it into the config, so it is part
of the build. `NUXT_PUBLIC_ZITADEL_PROJECT_ID` is public and is still read when
`nuxt build` runs; set it in the runtime environment to change it per
deployment.

### Module options

The module takes every option in the [options table](#options) under
`zitadel` and hands it to the server middleware, so `audience`,
`ignoredRoutes`, and the others apply just as they do in Surface 2; the
widgets call the same `proxyPath` the server proxies. A built server also takes
each option from its runtime environment as `NUXT_ZITADEL_<OPTION>`, for
example `NUXT_ZITADEL_AUDIENCE=my-api` or
`NUXT_ZITADEL_IGNORED_ROUTES='["/health"]'`: a list as JSON, or one entry as a
plain string. `proxyPath` is the exception: the widgets read their copy from
public runtime config, so change it in `nuxt.config.ts`, where the module sets
both.

### Reading auth state

`useAuth()` is auto-imported:

```vue
<script setup lang="ts">
const auth = useAuth();
</script>

<template>
  <p>{{ auth.isAuthenticated ? (auth.session.display ?? auth.session.identifier) : 'Not signed in' }}</p>
</template>
```

The returned state intentionally omits the raw JWT — use `getAuth(event)` in
a server route when you need the token to call upstream APIs:

```ts
import { getAuth } from '@zitadel/sdk-nuxt/server';

export default defineEventHandler((event) => {
  const auth = getAuth(event);
  if (!auth.isAuthenticated) throw createError({ statusCode: 401 });
  return { userId: auth.session.userId };
});
```

To guard a server route, call `ensureAuthenticated(event)` instead of checking `getAuth(event)` by hand. It returns the signed-in state, so `session` needs no null check:

```ts
import { ensureAuthenticated } from '@zitadel/sdk-nuxt/server';

export default defineEventHandler((event) => {
  const { session } = ensureAuthenticated(event);
  return { userId: session.userId };
});
```

A signed-out visitor is redirected with `303` to `loginPath` (default: the `loginPath` of the middleware, else `/login`), with the page they asked for in `next`, so the sign-in page can return them there. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control or bidirectional control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId` (at most 128 characters and no control or bidirectional control character), such as `ensureAuthenticated(event, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose`, `accountName` or `teamId` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. When the session cannot be judged yet, it answers `503` and never redirects. `ensureUnauthenticated(event, { redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a visitor with a sign-in pending, an `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account` in the URL, stays on the page, and so does a signed-out visitor or one whose session cannot be judged. An API route that should answer `401` rather than redirect keeps the `getAuth` check above.

### Cached routes

A route with the route rule `swr`, `cache` or `isr` has one stored answer for every visitor, and so has a handler that you wrap in `defineCachedEventHandler`. `useAuth()`, `getAuth(event)`, `getMe(event)` and `ensureAuthenticated(event)` therefore read as signed out there. A route rule stores only the answer to a `GET` or a `HEAD`, so a `POST` to such a route still reads the visitor's session. A visitor who goes on from a cached page without a full page load keeps the signed-out `useAuth()`. To show who is signed in on a cached page, use `useSession` or `ZitadelSignedIn` from `@zitadel/sdk-nuxt/components`, which read the session in the browser.

- To cache data per user, read the session in a handler that is not cached and pass the user id to a `defineCachedFunction`.
- Do not cache a route in `protectedRoutes`: a CDN or hosting platform that stored the page sends it without asking the app.
- Do not let a cache vary on `cookie` or `authorization`: the requests that the page makes while it renders then carry the visitor's credential, and a CDN is not told that the answer varies.
- Do not read the session in a `defineCachedEventHandler` with `headersOnly: true`: the module cannot tell that its answer is public.
- The middleware sets no session cookie on a route with such a rule, but it may on a handler that you wrap yourself. A CDN in front of that one must not store an answer with a `Set-Cookie` header.

### Login page

The module loads the widget elements in the browser for you, through a
client-only plugin, and provides the business copy overlay as
`useNuxtApp().$zitadelBusinessLocales`. There is nothing to install or register
beyond `@zitadel/sdk-nuxt`; do not import `@zitadel/components` yourself.
The typed Vue wrappers `ZitadelLogin`, `ZitadelLogout`, `ZitadelSession`, `ZitadelSignedIn` and `ZitadelSignedOut` come from
`@zitadel/sdk-nuxt/components`, so the same one package covers them too.

Render `<zitadel-login>` inside `<ClientOnly>`, binding the project
handle from the auto-imported `useZitadelProject()` composable — there is no
`api-base` attribute:

```vue
<script setup lang="ts">
const project = useZitadelProject();
</script>

<template>
  <main>
    <ClientOnly>
      <zitadel-login :project="project" post-sign-in-url="/admin" />
    </ClientOnly>
  </main>
</template>
```

To call the Zitadel API from your own code, use the auto-imported `useZitadelApi()` composable (for example from `onMounted`). It returns the typed client of the project the plugin configured from your project id, and throws if no project id is set, so you do not install `@zitadel/api` either.

```ts
onMounted(async () => {
  const { zitadelProjectId } = useRuntimeConfig().public;
  const session = await useZitadelApi().getMySession(zitadelProjectId);
});
```

## Widget events

The widgets are plain custom elements, so each event is a DOM `CustomEvent` that carries its payload in `detail`. The events and payloads are the same ones every SPA SDK exposes as callbacks.

| Widget event | Fires when | Detail | Widgets |
| --- | --- | --- | --- |
| `zitadel-flow-step` | Login shows a step, the first one included. | `{ step }` | Login |
| `zitadel-flow-input` | The visitor edits a field. | `{ name, value }` | Login |
| `zitadel-flow-complete` | The flow reaches a terminal step. | `{ behavior, redirect_uri?, handoff_token?, handoff_token_expires_at? }` | Login |
| `zitadel-flow-redirect` | The widget hands the browser to an identity provider; nobody is signed in yet. | `{ redirect_url, step }` | Login |
| `zitadel-flow-error` | The flow reports an error. | `{ message }` | Login |
| `zitadel-signout` | The user signs out. | `{ display, identifier }` | Logout, Session |

```vue
<zitadel-login :project="project" post-sign-in-url="/admin" @zitadel-flow-complete="track" />
```

## Surface 2 — direct middleware (hand-rolled)

An empty `url` or `projectSecret`, whether in the options or in the environment, counts as unset and falls back to the next source and then to the default (`http://localhost:8080` for `url`). The Nuxt module takes no `projectSecret`; set `NUXT_ZITADEL_PROJECT_SECRET` or `ZITADEL_PROJECT_SECRET`, or pass `projectSecret` here. A route in `protectedRoutes` matches its page however the path is spelled, so `/Admin` and `/%61dmin` are protected like `/admin`.

Without the module, create `server/middleware/auth.ts` yourself:

```ts
import { createZitadelMiddleware } from '@zitadel/sdk-nuxt/server';

const { zitadel } = useRuntimeConfig();

export default createZitadelMiddleware({
  url: zitadel.url,
  protectedRoutes: ['/admin', '/dashboard*'],
  loginPath: '/login',
});
```

The middleware runs on every request and does three things in one pass:

1. **Proxies** `/__nextgen/*` requests to the auth backend
2. **Verifies** the session JWT via JWKS using the Web Crypto API
3. **Redirects** unauthenticated requests to `loginPath` for protected routes, with the requested path and query string in `?next=`, where `<zitadel-login>` returns after sign-in

### Options

Both surfaces take these options: the module under `zitadel` in
`nuxt.config.ts`, the middleware as its argument.

A list option that arrives as a plain string from `NUXT_ZITADEL_*`, such as `/a,/b`, is split on commas, and each entry is trimmed.

| Option              | Type                 | Default                  | Description                                                                                                                |
| ------------------- | -------------------- | ------------------------ | -------------------------------------------------------------------------------------------------------------------------- |
| `url`                 | `string`             | `ZITADEL_URL` env, read when the server starts (`nuxt dev` also reads `.env.local`), else `http://localhost:8080` | Full URL of the Zitadel auth backend. A trailing slash is ignored.                                                         |
| `projectId`         | `string`             | the public project id (`runtimeConfig.public.zitadelProjectId`), else `ZITADEL_PROJECT_ID` at runtime; `createZitadelMiddleware` alone: `ZITADEL_PROJECT_ID`, else `NUXT_PUBLIC_ZITADEL_PROJECT_ID` | The project this app signs its users in to. A session of any other project on the server reads as signed out and keeps its cookie; with no project, no session counts. A built server takes it from `NUXT_ZITADEL_PROJECT_ID` |
| `proxyPath`         | `string`             | `"/__nextgen"`           | Path prefix proxied to the auth backend. Sign-in with an external provider currently requires the default: the provider returns to `/__nextgen/idp/{slug}/callback` |
| `protectedRoutes`   | `string[]`           | `[]`                     | Paths requiring a valid session. Trailing `*` matches sub-paths                                                            |
| `ignoredRoutes`     | `string[]`           | `[]`                     | Paths skipped entirely — no JWT check, no tunnelling. Useful for webhooks or health checks. Trailing `*` matches sub-paths |
| `loginPath`         | `string`             | `"/login"`               | Where to redirect unauthenticated users                                                                                    |
| `signInOptions`     | `object`             | unset                    | The `ensureAuthenticated()` options, for the redirect                                                                      |
| `allowedAlgorithms` | `string[]`           | `["RS256", "ES256"]`     | JWT `alg` values to accept. Tokens with any other algorithm are rejected before JWKS is fetched                            |
| `allowedTokenTypes` | `string[]`           | `["JWT", "at+JWT"]`      | Accepted `typ` header values (case-insensitive). Set to `[]` to disable this check                                         |
| `clockSkewMs`       | `number`             | `5000`                   | Clock skew tolerance in ms for `exp`, `nbf`, `iat`                                                                         |
| `jwksTimeoutMs`     | `number`             | `5000`                   | Timeout in ms for JWKS endpoint requests. Token is rejected if the fetch exceeds this window                               |
| `opaqueTokenTimeoutMs` | `number`          | `5000`                   | Timeout in ms for opaque (non-JWT) session validation via `GET /projects/{project_id}/sessions/me`                                               |
| `proxyTimeoutMs`    | `number`             | `5000`                   | Timeout in ms for upstream proxy requests; requests exceeding it abort with a network error                                |
| `audience`          | `string \| string[]` | not validated            | Expected `aud` claim value(s). When omitted, audience is not checked                                                       |

A signed-out request for a protected route is redirected with an absolute URL on the origin of the request, such as `https://app.example.com/login?next=%2Fadmin`. The proxy forwards a client's `x-forwarded-host` and `x-forwarded-proto` unchanged and sets them from the request only when the client sent none. It cannot tell a trusted CDN or load balancer from a client, and the server builds the OAuth issuer and the `Secure` decision for session cookies from those headers, so strip them at the edge when clients can reach the app directly.

## How JWT verification works

The verification pipeline is shared across SDKs and documented once in
[`@zitadel/sdk-core`](https://github.com/zitadel/nextgen/tree/main/packages/sdk-core#how-jwt-verification-works).
On top of it, the Nitro middleware refuses with a 400 any request that carries
an `x-zitadel-auth-token` header: that header is an internal channel, so a
client never sends it.

## Testing

To test an app that uses this SDK end to end, against a real local Zitadel server, use [`@zitadel/testing`](https://github.com/zitadel/nextgen/tree/main/packages/testing#readme) ([guide](https://preview.zitadel.com/docs/guides/test-your-app)).

## Reading the session in components

`useSession` from `@zitadel/sdk-nuxt/components` is the hook that `sdk-vue` exports, re-exported here by name together with `sessionStore` and the `ZitadelSession*` types. It reads the session in the browser only.

`useSession()` reads whether a user is signed in, and who, for an app's own UI. Use it for header navigation, account menus and other UI, where the stock `ZitadelSession` card is not enough. A route guard or loader is not a component: there, await `sessionStore().settled()` in the browser. It binds the framework's reactivity to `sessionStore`. The first component that uses it asks the server, with the same `GET /projects/{project_id}/sessions/me` read that the `ZitadelSession` card performs, and every component that uses the hook shares that one read, so a header, a menu and a profile link cause one request. The answer is kept for the rest of the page's life, so a component that mounts later reuses it instead of asking again; the store reads again on `refresh`, when another tab of the site signs in or out with the components or `signOut()`, when the Back button restores the page and once `configureZitadel()` supplies a missing project. A failed read is kept until one of these reads again. A mounted hook also reads again by itself when `configureZitadel()` stores a configuration for the first time, so a hook that showed `session.no_project` moves to its real answer, and it shows a sign-out by `signOut()` or the stock components at once.

```vue
<script setup lang="ts">
import { useSession } from '@zitadel/sdk-nuxt/components';

const { status, session } = useSession();
</script>

<template>
  <span v-if="status === 'loading'" />
  <span v-else-if="status === 'error'" role="alert">Session unavailable</span>
  <a v-else-if="status === 'authenticated'" href="/profile">
    {{ session?.display ?? session?.identifier ?? 'Account' }}
  </a>
  <a v-else href="/login">Sign in</a>
</template>
```

`status`, `session`, `error` and `isRefreshing` are refs typed as read-only, so destructuring the result keeps them reactive. `refresh` is a plain function.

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

`ZitadelSession` here is the Vue wrapper from `@zitadel/sdk-nuxt/components`, so its sign-out event is the `@signout` listener; a raw `<zitadel-session>` element takes `@zitadel-signout` instead.

Outside components in the browser, `sessionStore()` returns the same shared read: `settled()` resolves with the newest answer once no read is running, for a guard that runs in the browser, and `refresh()` reads again. On a server it reads nothing: `settled()` and `refresh()` resolve with `loading` at once, so a guard or loader that runs on the server reads the session with `getAuth()` instead.

## Signing in and signing out

Reading the session is a hook, and doing something with it is a function. `signIn` and `signOut` are plain functions: call them from an event handler or any other code in the browser. They are not hooks and need no component. On a server `signIn` throws and `signOut` rejects.

```ts
import { signIn, signOut } from "@zitadel/sdk-nuxt/components";

signIn({ redirectTo: "/reports" });

await signOut({ redirectTo: "/" });
```

`signIn({ redirectTo, loginPath })` sends the browser to `loginPath`, which is `/login` unless you pass another, with `?next=<redirectTo>` when you pass `redirectTo`. `ZitadelLogin` on that page returns to the path after sign-in, if it has a `postSignInUrl`. `loginPath` must be on your app's own origin, and includes your base path if the app has one, as in `/app/login`. `redirectTo` must be a path on your app's own origin, such as `/reports?tab=open`; anything else throws and nothing is navigated.

`signIn({ redirectTo, loginPath, accountName, flowPurpose, teamId })` also puts `accountName`, `flowPurpose` and `teamId` on the login URL as the `account_name`, `flow_purpose` and `team_id` query parameters, next to `next`. Omitted options add nothing. An invalid `flowPurpose`, `accountName` or `teamId` is refused with the error code `E_ZITADEL_NAVIGATION_REFUSED`, and nothing is navigated; the message never holds the account name. For example, `signIn({ accountName: "ada@example.com", flowPurpose: "register" })` goes to `/login?account_name=ada%40example.com&flow_purpose=register`.

`signOut({ redirectTo })` revokes the session in the project of `configureZitadel()`, and then navigates to `redirectTo` when you pass one. When it ends a session, it tells the other tabs of the site as `ZitadelLogout` does and fires `zitadel-signout` on `document`. A user who is already signed out counts as success and gets no event, unless the page still showed that user: then the event fires once. Unless `redirectTo` leaves the page, the session hooks and a mounted `ZitadelSession` or `ZitadelLogout` then show the user as signed out. `configureZitadel()` must have run on the page that calls `signOut`, not only on the login page, otherwise the promise rejects. If the server does not answer a request within 10 seconds, the promise rejects and nothing is navigated. A `redirectTo` that is not an http or https target is refused before the session is touched. Calls made at the same time share one request and only one fires the event.

## Reacting to sign-in and sign-out

Subscribing is a function too. `onSignedIn(callback)` and `onSignedOut(callback)` call your code when the user signs in or out while the page is open, and each returns the function that stops listening. They are not hooks and need no component.

```ts
import { onSignedIn, onSignedOut } from "@zitadel/sdk-nuxt/components";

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

```vue
<script setup lang="ts">
import { ZitadelSignedIn, ZitadelSignedOut } from '@zitadel/sdk-nuxt/components';
</script>

<template>
  <ZitadelSignedIn>
    <a href="/profile">Profile</a>
  </ZitadelSignedIn>
  <ZitadelSignedOut>
    <a href="/login">Sign in</a>
  </ZitadelSignedOut>
</template>
```

They read the same session as `useSession()`. Neither shows anything on the server, while the session is loading or when the first read failed. To render those states, use `useSession()`. A session that is revoked elsewhere shows after `refresh()` or a reload.

They are for display only and are not access control. Do not put private data inside them, and protect pages and data on the server.

Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page.

Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.

## Reading the signed-in user in components

`useUser` from `@zitadel/sdk-nuxt/components` is the hook that `sdk-vue` exports, re-exported here by name.

`useUser()` reads who is signed in, for an app's own UI that needs only the user. It is the user view of the session: it shares the read of `useSession()` so a page that uses both causes one request, and it never carries a token. It keeps its answer for the rest of the page's life, as the session hook does, and it reads again whenever the session hook does. The result holds `status`, which is `loading`, `authenticated`, `unauthenticated` or `error`; `user`, the client-safe identity or `null`; `error`; `isRefreshing`; and `refresh()`, which reads the session again and updates every component that uses the hook. `status`, `user`, `error` and `isRefreshing` are read-only refs, so destructuring the result keeps them reactive. `loading` means unknown and `error` means no answer yet, and neither means signed out.

```vue
<script setup lang="ts">
import { useUser } from '@zitadel/sdk-nuxt/components';

const { status, user } = useUser();
</script>

<template>
  <p v-if="status === 'authenticated'">Hello, {{ user?.display ?? user?.identifier }}</p>
</template>
```
