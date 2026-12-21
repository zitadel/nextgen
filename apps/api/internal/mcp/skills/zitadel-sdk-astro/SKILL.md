---
name: zitadel-sdk-astro
description: >-
  Integrate Zitadel authentication into an existing or custom Astro app with
  @zitadel/sdk-astro. Use when the user wants login, logout, session handling,
  or protected routes in an Astro app: adding the middleware, reading auth
  state in a page or endpoint, or rendering the `<zitadel-login>` and
  `<zitadel-session>` widgets.
---

# @zitadel/sdk-astro

An Astro middleware and helpers that add Zitadel auth to an Astro app. The
middleware proxies auth traffic same-origin under `/__nextgen`, verifies the
session JWT via JWKS on the server, writes the result to
`context.locals.zitadelAuth`, and redirects unauthenticated requests on
protected routes. `/components` registers the `<zitadel-*>` widgets in the
browser, so one package is enough.

## When to use

Use this skill to wire Zitadel sign-in into an Astro app, new or existing, or to
change a wiring that is already there. It covers the app's code. The project,
its secret, the env files and the login configuration come from
`zitadel project create` and `zitadel deploy`: the `zitadel-add-login` skill
takes you through the whole job and sends you here for the Astro part.

## Install

```bash
pnpm add @zitadel/sdk-astro@latest
```

Peer deps: `astro ^5.0.0 || ^6.0.0 || ^7.0.0`. The app renders pages on
demand: `output: 'server'` with an adapter, or `export const prerender = false`
on the pages that need a session. The middleware passes prerendered pages
untouched, and fails the build for one that is in `protectedRoutes`.

The project admits the app by its origin, so run the dev server on that port
and keep it there: set `server: { port: 4321 }` in `astro.config.mjs` and run
`astro dev --port 4321`, or a server that finds the port taken moves to another
one, whose origin sign-in refuses.

## Integrate

**1. Server middleware.** Declare the settings in `astro.config.mjs` with
`envField`, so Astro serves them from the server-only `astro:env/server`:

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

Then create or extend `src/middleware.ts`:

```ts
import { ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET, ZITADEL_URL } from 'astro:env/server';
import { createZitadelMiddleware } from '@zitadel/sdk-astro/server';

export const onRequest = createZitadelMiddleware({
  url: ZITADEL_URL,
  projectSecret: ZITADEL_PROJECT_SECRET,
  projectId: ZITADEL_PROJECT_ID,
  protectedRoutes: ['/admin', '/dashboard*'], // trailing * matches sub-paths
  loginPath: '/login',
});
```

Do not read them from `process.env`: Astro never puts `.env` files there.
Compose with other middleware via `sequence()` from `astro:middleware`.
Sessions count only in the app's own project: `projectId`, else
`ZITADEL_PROJECT_ID`, else `PUBLIC_ZITADEL_PROJECT_ID`. With none set, nobody is
signed in.

**2. Guard a page** with `ensureAuthenticated(Astro)` in a page or endpoint. It returns
`{ redirect }` instead of the state, because Astro cannot throw a redirect out of a page:
that field holds the response for a signed-out visitor (sent to `loginPath`, default
`/login`, with the page in `next`) and for a session that cannot be judged yet (`503`,
never a redirect). When the URL of the request is not the page, pass the page as `pageUrl`:
only its path and query are used. When the app is served under a base path, pass it as `basePath`, so a sign-in page behind the guard is still found. A `redirectTo` must stay on the origin of the request, and a page that is its own `redirectTo` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP`. Next.js adds the base path to a redirect itself, so its `loginPath` and `redirectTo` leave it out. To pre-fill the sign-in page or scope it to one team, pass `accountName` (at most 254 characters and no control character), `flowPurpose` (one of `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`) or `teamId`, such as `ensureAuthenticated(Astro, { accountName: "ada@example.com", flowPurpose: "register" })`. They go to the login page as `account_name`, `flow_purpose` and `team_id`, next to `next`, and an omitted option adds nothing. A bad `flowPurpose` or `accountName` throws `E_ZITADEL_NAVIGATION_REFUSED`, and its message never holds the account name. `<zitadel-login>` pre-fills the field and never submits the account name for the user. The account name shows in the URL, in server logs and in browser history; it carries no secret and the server never trusts it, so pass an address and never a password or token. Return it when present; otherwise the value is the signed-in state:

```astro
---
import { ensureAuthenticated } from '@zitadel/sdk-astro/server';

const guard = ensureAuthenticated(Astro);
if ("redirect" in guard) {
  return guard.redirect;
}
---
<p>{guard.session.identifier}</p>
```

`ensureUnauthenticated(Astro, { redirectTo })` is the mirror for a sign-in page: it returns
`{ redirect }` for a signed-in visitor (sent to `redirectTo`, default `/`), and `undefined`
when a sign-in is pending through `auth_request` or `flow`, or the visitor is signed out.
Keep `getAuth(Astro)` to read the state without stopping the request, and pass only
client-safe fields to an island, never the raw token.

`getMe(Astro)` reads the signed-in user's own data (`profile()` and the other
reads) on the server.

**3. Render the widgets.** Use `<zitadel-login>`, `<zitadel-session>` and
`<zitadel-logout>` as plain tags, and configure them in a page `<script>`,
importing `@zitadel/sdk-astro/components`, which registers the elements:

```astro
<zitadel-login purpose="login" post-sign-in-url="/admin"></zitadel-login>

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

**4. No hooks.** Astro has no component lifecycle, so there is no `useSession`, `useUser`,
`useMy*`, `ZitadelSignedIn` or `ZitadelSignedOut`. Read the session on the
server with `getAuth(Astro)` and render conditionally. In the browser, call
`sessionStore()` and `userStore()` from `@zitadel/sdk-astro/components` in any
`<script>` or island: they are one shared store for the whole page, so two
separate components that read it share one request and one answer, and a
sign-in or sign-out shows in both. `snapshot.status` is `loading`,
`authenticated`, `unauthenticated` or `error`; `loading` means unknown and
`error` means no answer yet, so never redirect on `error`.

## Widget props and events

The elements are `<zitadel-login>`, `<zitadel-logout>` and `<zitadel-session>`. Their attributes,
properties and events are in the package README and in the `components` types. Do not guess an
attribute or event name.

## Read these, don't guess

The package README at `node_modules/@zitadel/sdk-astro/README.md` and the
`.d.ts` types under `dist/` (start at `dist/server.d.ts` and
`dist/components.d.ts`, with `dist/client.d.ts` for the configuration) are authoritative and versioned with the installed
package, so read them before wiring anything and let them override anything
remembered. This skill teaches the pattern, not a full catalog of options or the
shared JWT-verification pipeline (that lives in `@zitadel/sdk-core`). Check exact option names and defaults against the installed version rather than assuming.

## Gotchas

- **Signing in and out from your own UI.** Call `signIn()` and `signOut()` from
  `@zitadel/sdk-astro/components` in an event handler in the browser. Do not
  build the login URL or call the sessions API by hand. The README has the options.
- **Import the browser entry only in a `<script>` or island.** `/server` and
  `/client` load on edge runtimes and export no widgets; `/components` registers
  custom elements and belongs in the browser.
- **Set `project` as an element property in a script.** Server-rendered markup
  cannot carry an object, so the page `<script>` assigns it.
- **Never prerender `src/pages/404.astro`.** The proxy path has no page, so Astro answers it
  from its 404 route and the middleware runs there; a prerendered 404 page leaves
  `/__nextgen/*` answering 404.
- **Prerendered pages are not protected.** They have no request when Astro builds
  them, so the middleware skips them; protect only on-demand pages.
- **Keep `App.Locals` declared.** The package merges `zitadelAuth` into it, so
  `src/env.d.ts` must keep `/// <reference types="astro/client" />`.
