---
name: zitadel-sdk-nuxt
description: >-
  Integrate Zitadel authentication into an existing or custom Nuxt app with
  @zitadel/sdk-nuxt. Use when the user wants login, logout, session handling, or
  protected routes in a Nuxt 4 app — registering the Nuxt module, reading auth
  state, or rendering the `<zitadel-login>` / `<zitadel-logout>` components.
---

# @zitadel/sdk-nuxt

A Nuxt module, Nitro middleware, and composables that add Zitadel
auth to a Nuxt 4 app. The module proxies auth traffic same-origin under
`/__nextgen`, verifies the session JWT via JWKS on the server, seeds auth state
into SSR and hydrates it on the client, and gates protected routes.

## When to use

Use this skill to wire Zitadel sign-in into a Nuxt app, new or existing, or to
change a wiring that is already there. It covers the app's code. The project,
its secret, the env files and the login configuration come from
`zitadel project create` and `zitadel deploy`: the `zitadel-add-login` skill
takes you through the whole job and sends you here for the Nuxt part.

It also covers wiring the middleware without the module.

## Install

```bash
pnpm add @zitadel/sdk-nuxt@latest
```

Peer dependencies: `nuxt >=4`, `h3 ^1.15.0`.

## Integrate

The recommended path is the Nuxt module. Register it under the `zitadel` key:

```ts
// nuxt.config.ts
export default defineNuxtConfig({
  modules: ['@zitadel/sdk-nuxt/module'],
  zitadel: {
    protectedRoutes: ['/admin', '/dashboard*'], // trailing * matches sub-paths
    loginPath: '/login',
  },
});
```

The module registers the Nitro middleware and auth plugin and auto-imports the
composables — no manual `server/middleware/auth.ts`. It reads `ZITADEL_URL`,
`NUXT_PUBLIC_ZITADEL_PROJECT_ID`, and the server-only `ZITADEL_PROJECT_SECRET`
from the environment, or in `nuxt dev` from `.env.local` when the environment
has none (Nuxt itself loads only `.env`). `url` and the project secret default to `ZITADEL_URL` and
`ZITADEL_PROJECT_SECRET`; pass `zitadel.url` only to override. A built server
reads `ZITADEL_URL` and `ZITADEL_PROJECT_SECRET` from its own runtime environment (`NUXT_ZITADEL_URL`
and `NUXT_ZITADEL_PROJECT_SECRET` take precedence) and never has them baked
into `.output/`. A `zitadel.url` or `runtimeConfig.public.zitadelProjectId` in
`nuxt.config.ts` wins over the variables. Sessions count only in the app's own
project, the public project id unless `zitadel.projectId` names one: with none,
nobody is signed in.

Two more changes in `nuxt.config.ts` and `app.vue` that a new app needs:

```ts
// nuxt.config.ts, beside `modules` and `zitadel`: the raw <zitadel-*> tags are web
// components, not Vue ones; without this Vue logs "Failed to resolve component" on every render.
export default defineNuxtConfig({
  vue: { compilerOptions: { isCustomElement: (tag) => tag.startsWith('zitadel-') } },
});
```

A new Nuxt app's `app.vue` renders `<NuxtWelcome />` and no `<NuxtPage />`, so
no page under `pages/` ever renders, `/login` included. Replace it:

```vue
<!-- app.vue -->
<template>
  <NuxtPage />
</template>
```

The module also loads the web components in the browser through a client-only
plugin and provides the business copy overlay as
`useNuxtApp().$zitadelBusinessLocales`. Do not install or import
`@zitadel/components` in the app.
The typed Vue wrappers come from `@zitadel/sdk-nuxt/components`, so one package is enough.

Login and logout pages bind the project handle from `useZitadelProject()` inside
`<ClientOnly>`; navigation after each flow is driven by the URL props (there is
no `api-base` attribute):

```vue
<script setup lang="ts">
const project = useZitadelProject();
</script>

<template>
  <ClientOnly>
    <zitadel-login :project="project" post-sign-in-url="/admin" />
    <!-- on a logout page: -->
    <zitadel-logout :project="project" post-sign-out-url="/login" />
  </ClientOnly>
</template>
```

Read auth state in any component via the auto-imported `useAuth()` (it omits the
raw JWT by design). When you need the token to call upstream APIs, use
`getAuth(event)` from `@zitadel/sdk-nuxt/server` inside a server route:

```ts
import { getAuth } from '@zitadel/sdk-nuxt/server';

export default defineEventHandler((event) => {
  const auth = getAuth(event);
  if (!auth.isAuthenticated) throw createError({ statusCode: 401 });
  return { userId: auth.session.userId };
});
```

To guard a server route, call `ensureAuthenticated(event)` instead. It returns the signed-in state, so `session` needs no null check. A signed-out visitor is redirected to `loginPath` (default: the `loginPath` of the middleware, else `/login`) with the page in `next`. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. A session that cannot be judged yet answers `503` and never redirects. `ensureUnauthenticated(event, { redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a sign-in pending through `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account` stays. An API route that should answer `401` keeps the `getAuth` check.

The other middleware options (`ignoredRoutes`, `audience`,
`allowedAlgorithms`, `clockSkewMs`, the timeouts) go under `zitadel` too, and a
built server takes each one from `NUXT_ZITADEL_<OPTION>` (a list as JSON). Only
an app without the module hand-rolls `server/middleware/auth.ts` with
`createZitadelMiddleware(...)` from `@zitadel/sdk-nuxt/server`.

**Dev port.** The project admits the origin the app is served from, so pin it
in the `dev` script: `nuxt dev --port 3000` (the port of the origin it was
created with). Without it Nuxt moves to another port when 3000 is taken, and
sign-in is refused there because that origin is not admitted.

**Running the build.** A built server reads its variables from the process
environment only; `nuxt preview` and `node .output/server/index.mjs` do not
read `.env.local`, so sign-in fails with a 401 on the session exchange. Locally,
run `node --env-file=.env.local .output/server/index.mjs`. On a host, set
`ZITADEL_URL`, `ZITADEL_PROJECT_SECRET` and `NUXT_PUBLIC_ZITADEL_PROJECT_ID` in
its environment.

## Widget props and events

The widgets are rendered as raw custom elements, so bind their props by the element's own names, in kebab-case in a template (`post-sign-in-url`, `project-id`). The `@zitadel/sdk-vue` skill lists each prop under its wrapper name in camelCase. The table below lists the events.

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

## Read these, don't guess

The package README at `node_modules/@zitadel/sdk-nuxt/README.md` and the bundled
`.d.ts` types (`dist/index.d.ts`, `dist/server.d.ts`) are authoritative and
versioned with the installed package — read them before wiring anything, and let
them override anything remembered. This skill teaches the pattern, not a full
catalog of options, attributes, or the shared JWT-verification pipeline (that
lives in `@zitadel/sdk-core`). Check the exact option names, defaults, and
component attributes against the installed version rather than assuming.

## Gotchas

- **Signing in and out from your own UI.** Call `signIn()` and `signOut()`, the plain functions the
  SDK exports beside its session read, from an event handler in the browser. They are not hooks. Do
  not build the login URL or call the sessions API by hand. The README has the options.
- **Reacting to a sign-in or sign-out.** Call `onSignedIn(callback)` and `onSignedOut(callback)`,
  the plain functions the SDK exports beside `signIn()` and `signOut()`, instead of watching the
  session in a hook. Each returns the function that stops listening. Neither is called for a page
  that loads already signed in or signed out. Register `onSignedIn` outside signed-out content, which the sign-in widget can remove before the call.
  The README has the details.
- **Project id is mandatory.** Without `NUXT_PUBLIC_ZITADEL_PROJECT_ID` (or
  `runtimeConfig.public.zitadelProjectId`) the plugin silently skips
  `configureZitadel()`, so `useZitadelProject()` is `null` and
  `<zitadel-login>` never initializes.
- **Do not depend on `@zitadel/components`.** The module loads the elements
  itself; importing them in a page `<script setup>` would run during SSR, so
  leave that to the module and wrap the elements in `<ClientOnly>`.
- **Keep `proxyPath` at `/__nextgen` for external sign-in.** The module moves
  the server proxy and the widgets together, but a provider returns the browser
  to `/__nextgen/idp/{slug}/callback`, which is proxied only under the default
  prefix.
- **`useAuth()` never carries the JWT.** It is omitted so the token is not
  serialized into the SSR payload; use `getAuth(event)` server-side for it.
- **A cached route renders signed out.** With the route rule `swr`, `cache` or
  `isr`, and in a `defineCachedEventHandler`, every visitor gets the same stored
  answer, so `useAuth()` and `getAuth(event)` read as signed out there. Show who
  is signed in with `useSession`, which reads in the browser. Do not cache a
  protected route, and do not let a cache vary on `cookie`.

- Reading who is signed in from components: `useSession` from
  `@zitadel/sdk-nuxt/components` (it takes no arguments). It reads in the
  browser only: on a server and during hydration it is `loading`, which is
  unknown, not signed out, and its `error` status means no answer yet, so never
  redirect to sign-in on `error` and keep no auth state of your own. A sign-out
  in place updates every component by itself: the hook shares the session with `signOut()` and the stock session and logout
  components, so it shows their sign-out without another read. It does not read again on the flow-complete event,
  which fires before the sign-in is exchanged for the session cookie; an app
  that completes a sign-in in place and exchanges the handoff itself calls
  `refresh` once its exchange is done. It reads the project that
  `configureZitadel()` set up in this browser page. A mounted hook also reads
  again when `configureZitadel()` stores a configuration for the first time. The
  README has the result fields and the statuses.

- To show UI only to signed-in or only to signed-out visitors, use `ZitadelSignedIn` and `ZitadelSignedOut` from `@zitadel/sdk-nuxt/components`. They read the same session as `useSession`, and show neither on a server, while loading or when the first read failed. They are for display only, not access control: never put private data inside them. Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.

- Reading only the signed-in user from components: `useUser` from
  `@zitadel/sdk-nuxt/components` (it takes no arguments). It is the user view of
  the session: it shares the read of `useSession`, loads the same way and never
  carries a token. The README has the result fields and the statuses.