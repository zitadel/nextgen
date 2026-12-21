---
name: zitadel-sdk-sveltekit
description: >-
  Integrate Zitadel authentication into an existing or custom SvelteKit app with
  @zitadel/sdk-sveltekit. Use when the user wants login, logout, session
  handling, or protected routes in a SvelteKit 3 app — adding the `handle` hook,
  reading auth state in a load function, or rendering the `ZitadelLogin` /
  `ZitadelSession` widgets.
---

# @zitadel/sdk-sveltekit

A SvelteKit `handle` hook and helpers that add Zitadel auth to a
SvelteKit app. The hook proxies auth traffic same-origin under `/__nextgen`,
verifies the session JWT via JWKS on the server, writes the result to
`event.locals.zitadelAuth`, and redirects unauthenticated requests on protected
routes. It also re-exports the widgets from `/components`, so one package is enough.

## When to use

Use this skill to wire Zitadel sign-in into a SvelteKit app, new or existing, or to
change a wiring that is already there. It covers the app's code. The project,
its secret, the env files and the login configuration come from
`zitadel project create` and `zitadel deploy`: the `zitadel-add-login` skill
takes you through the whole job and sends you here for the SvelteKit part.

## Install

```bash
pnpm add @zitadel/sdk-sveltekit@latest @zitadel/sdk-svelte@latest
```

The widgets come from `@zitadel/sdk-svelte`, which `@zitadel/sdk-sveltekit/components`
re-exports; it must be in the app's own `package.json` too, or the Svelte Vite
plugin does not compile it. Peer deps: `@sveltejs/kit ^3.0.0`, `svelte ^5.0.0`.

The project admits the app by its origin, so run the dev server on that port
and keep it there: add `--strictPort` to the `dev` script (`vite dev --port 5173
--strictPort`), or a server that finds the port taken moves to another one,
whose origin sign-in refuses.

## Integrate

**1. Server hook.** Declare the settings in `src/env.ts` (SvelteKit 3), so
SvelteKit serves them from the server-only `$app/env/private` — from
`.env.local` in dev, from the platform in production. An app that already
has `src/env.ts` adds the three entries to its own `defineEnvVars` call:

```ts
import { defineEnvVars } from '@sveltejs/kit/env';

export const variables = defineEnvVars({
  ZITADEL_URL: {},
  ZITADEL_PROJECT_SECRET: {},
  ZITADEL_PROJECT_ID: {},
});
```

Then create or extend `src/hooks.server.ts`:

```ts
import { ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET, ZITADEL_URL } from '$app/env/private';
import { createZitadelHandle } from '@zitadel/sdk-sveltekit/server';

export const handle = createZitadelHandle({
  url: ZITADEL_URL,
  projectSecret: ZITADEL_PROJECT_SECRET,
  projectId: ZITADEL_PROJECT_ID,
  protectedRoutes: ['/admin', '/dashboard*'], // trailing * matches sub-paths
  loginPath: '/login',
});
```

Do not read them from `process.env`: SvelteKit never puts `.env` files there.
Compose with other hooks via
`sequence()` from `@sveltejs/kit/hooks`. Sessions count only in the app's own
project: `projectId`, else `ZITADEL_PROJECT_ID`, else
`VITE_ZITADEL_PROJECT_ID`. With none set, nobody is signed in.

**2. Read auth server-side** with `getAuth(event)` in a load function or
endpoint, and forward only client-safe fields to the page — never the raw token:

```ts
import { ensureAuthenticated } from '@zitadel/sdk-sveltekit/server';

export const load = (event) => {
  const { session } = ensureAuthenticated(event);
  return { identifier: session.identifier };
};
```

`ensureAuthenticated(event)` returns the signed-in state, so `session` needs no null check. A signed-out visitor goes to `loginPath` (default: the `loginPath` of the middleware, else `/login`) with the page in `next`. When the URL of the request is not the page, as in a server function that a client-side navigation calls, pass the page as `pageUrl`: only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId`, such as `ensureAuthenticated(event, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose` or `accountName` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. A session that cannot be judged yet answers `503` and never redirects. `ensureUnauthenticated(event, { redirectTo })` is the mirror for a sign-in page: a signed-in visitor goes to `redirectTo` (default `/`), and a sign-in pending through `auth_request` or `flow` stays. Keep `getAuth(event)` for reading the state without stopping the request.

`protectedRoutes` only guards full page loads. To keep a page from rendering at
all without a session, guard it in a `+page.server.ts` load like the one above —
SvelteKit runs that load on the server for client-side navigation too. A
universal `+page.ts` load does not work: it runs in the browser, where `locals`
are not available.

**3. Render the widgets** from `@zitadel/sdk-sveltekit/components`, mounted on the client only
(set a flag in `onMount` and wrap the widget in `{#if mounted}`):

```svelte
<script lang="ts">
  import { onMount } from 'svelte';
  import { ZitadelLogin, configureZitadel } from '@zitadel/sdk-sveltekit/components';

  const project = configureZitadel({
    projectId: import.meta.env.VITE_ZITADEL_PROJECT_ID,
    proxyPath: '/__nextgen',
  });

  let mounted = $state(false);
  onMount(() => (mounted = true));
</script>

{#if mounted}
  <ZitadelLogin {project} purpose="login" postSignInUrl="/admin" />
{/if}
```

`<ZitadelSession {project} postSignOutUrl="/login" />` renders the signed-in
card with sign-out, and `<ZitadelLogout>` a sign-out control on its own; mount
them the same way.

## Widget props and events

`ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` from `@zitadel/sdk-sveltekit/components` are the `@zitadel/sdk-svelte` widgets, so read its skill for the widget props and events.

## Read these, don't guess

The package README at `node_modules/@zitadel/sdk-sveltekit/README.md` and the
`.d.ts` types under `dist/` (start at `dist/server.d.ts` and `dist/client.d.ts`
and follow their re-exports) are authoritative and versioned with the installed
package — read them before wiring anything, and let them override anything
remembered. This skill teaches the pattern, not a
full catalog of options or the shared JWT-verification pipeline (that lives in
`@zitadel/sdk-core`). For widget props and callbacks, read
`node_modules/@zitadel/sdk-svelte/README.md` and its types. Check exact option
names and defaults against the installed version rather than assuming.

## Gotchas

- **Signing in and out from your own UI.** Call `signIn()` and `signOut()`, the plain functions the
  SDK exports beside its session read, from an event handler in the browser. They are not hooks. Do
  not build the login URL or call the sessions API by hand. The README has the options.
- **Import widgets from `/components`, not `/server` or `/client`.** Those two
  entries load on edge runtimes and export no widgets.
- **Mount the widgets client-side only.** Their config is set as element
  properties, which server-rendered markup cannot carry; use `onMount`, not the
  deprecated `$app/environment` (SvelteKit 3).
- **Keep `App.Locals` declared.** The package merges `zitadelAuth` into it, so
  `src/app.d.ts` must keep the `App` namespace with a `Locals` interface.
- **Client-side navigation skips the hook.** Without a `+page.server.ts` guard,
  only the `ZitadelSession` card sends a signed-out visitor away.

- Reading who is signed in from components: `useSession` from
  `@zitadel/sdk-sveltekit/components` (it takes no arguments). It reads in the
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

- To show UI only to signed-in or only to signed-out visitors, use `ZitadelSignedIn` and `ZitadelSignedOut` from `@zitadel/sdk-sveltekit/components`. They read the same session as `useSession`, and show neither on a server, while loading or when the first read failed. They are for display only, not access control: never put private data inside them. Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.

- Reading only the signed-in user from components: `useUser` from
  `@zitadel/sdk-sveltekit/components` (it takes no arguments). It is the user
  view of the session: it shares the read of `useSession`, loads the same
  way and never carries a token. The README has the result fields and the
  statuses.