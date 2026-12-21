---
name: zitadel-sdk-angular
description: >-
  Integrate Zitadel authentication into an Angular app with @zitadel/sdk-angular
  — the client-side SPA components for login, registration, logout, and the
  signed-in session card. Use when adding or wiring Zitadel auth, a login or
  registration screen, or session handling into an Angular app, new or existing.
---

# @zitadel/sdk-angular

Angular wrapper components for the Zitadel auth UI in a client-side SPA.

## When to use

Use this skill to wire Zitadel sign-in into a Angular app, new or existing, or to
change a wiring that is already there. It covers the app's code. The project,
its secret, the env files and the login configuration come from
`zitadel project create` and `zitadel deploy`: the `zitadel-add-login` skill
takes you through the whole job and sends you here for the Angular part.

## Install

```sh
npm install @zitadel/sdk-angular@latest
```

Peer dependencies: `@angular/core` and `@angular/common`, both `>=19` (signal `input()` is stable from 19), and `@angular/router` `>=19`, optional, for the route guards. Requires TypeScript ≥ 5.0.

## Integrate

The components are **standalone**: import them directly into a component's
`imports`. Register the project once in the application's providers. Every widget
and hook then reads it without a `project` input.

1. Add `provideZitadel(...)` to `app.config.ts`:

   ```ts
   import type { ApplicationConfig } from '@angular/core';
   import { provideZitadel } from '@zitadel/sdk-angular';
   import { ZITADEL_PROJECT_ID, ZITADEL_PUBLISHABLE_KEY } from './zitadel-project';

   export const appConfig: ApplicationConfig = {
     providers: [
       provideZitadel({
         projectId: ZITADEL_PROJECT_ID,
         publishableKey: ZITADEL_PUBLISHABLE_KEY,
         proxyPath: '/__nextgen',
       }),
     ],
   };
   ```

   The project is registered before the first component renders, so `injectSession()`
   and the widgets see it on the first render, including in lazy-loaded routes.

   ```ts
   import { Component } from '@angular/core';
   import { ZitadelLogin } from '@zitadel/sdk-angular';

   @Component({
     standalone: true,
     imports: [ZitadelLogin],
     template: `<zitadel-auth-login
       purpose="login"
       postSignInUrl="/"
     />`,
   })
   export class LoginPage {}
   ```

   `configureZitadel(...)` and the `[project]` input still work. Use them when a
   component needs a different project than the app's own.

2. Logout and the signed-in session card need no project input either:

   ```html
   <zitadel-auth-logout postSignOutUrl="/login" />
   <zitadel-auth-session postSignOutUrl="/login" />
   ```

3. Wire them into your routes as ordinary standalone components, e.g. a
   `/login` route rendering `LoginPage` and a `/logout` route rendering a
   component that imports `ZitadelLogout`. `flowPurpose="login"` vs
   `flowPurpose="register"` on `<zitadel-auth-login>` selects sign-in vs
   registration; `postSignInUrl` / `postSignOutUrl` are where the widget sends
   the user afterwards.

4. The widgets call `${proxyPath}/…` **same-origin** (default `/__nextgen`). For
   local development you can instead point `proxyPath` straight at the backend
   (cross-origin), e.g. `proxyPath: 'http://localhost:8080'` (the `zitadel start`
   local runtime default port).

### Local development

Angular's CLI hands no environment variable to browser code, so a small script
writes the project's id and publishable key from `.env.local` into a module
the app imports. The publishable key is safe in a browser bundle; the secret
in the same file is never copied. Add `scripts/zitadel-project.mjs`:

```js
// Writes src/app/zitadel-project.ts from .env.local, which `zitadel project create` writes.
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { parseEnv } from "node:util";

const env = {
  ...(existsSync(".env.local") ? parseEnv(readFileSync(".env.local", "utf8")) : {}),
  ...process.env,
};
for (const name of ["ZITADEL_PROJECT_ID", "ZITADEL_PUBLISHABLE_KEY"]) {
  if (!env[name]) {
    throw new Error(`${name} is not set: add it to .env.local or to the environment.`);
  }
}
writeFileSync(
  "src/app/zitadel-project.ts",
  `export const ZITADEL_PROJECT_ID = ${JSON.stringify(env.ZITADEL_PROJECT_ID)};\n` +
    `export const ZITADEL_PUBLISHABLE_KEY = ${JSON.stringify(env.ZITADEL_PUBLISHABLE_KEY)};\n`,
);
```

Run it before Angular in `package.json` (`"prestart": "node scripts/zitadel-project.mjs"`,
and the same as `prebuild` and `pretest`), and add `src/app/zitadel-project.ts`
to `.gitignore`.

The widgets call `/__nextgen` on the app's own origin, so the dev server
forwards that path to Zitadel. Add `proxy.conf.cjs`:

```js
const { existsSync, readFileSync } = require("node:fs");
const { parseEnv } = require("node:util");

const env = existsSync(".env.local") ? parseEnv(readFileSync(".env.local", "utf8")) : {};
const target = process.env.ZITADEL_URL ?? env.ZITADEL_URL;
if (!target) {
  throw new Error("ZITADEL_URL is not set: add it to .env.local or to the environment.");
}

// A plain forward that adds no credential (the browser sends the publishable key itself).
// X-Forwarded-Prefix tells the server its issuer lives under the prefix.
const toZitadel = (rewrite) => ({
  target,
  changeOrigin: true,
  xfwd: true,
  headers: { "X-Forwarded-Prefix": "/__nextgen" },
  pathRewrite: rewrite,
  rewrite,
});

module.exports = {
  "/__nextgen": toZitadel((path) => path.replace(/^\/__nextgen/, "").replace(/^(?!\/)/, "/")),
  // RFC 8414 puts the well-known segment before the issuer's path.
  "/.well-known/oauth-authorization-server/__nextgen": toZitadel((path) =>
    path.replace("/__nextgen", ""),
  ),
};
```

and name it in `angular.json`, under the project's
`architect.serve.options`: `"proxyConfig": "proxy.conf.cjs"`. Serve on the port
whose origin the project admits (`--origin` of `project create`, 4200 by
default).

## Widget props and events

`ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` take the props below, spelled the same in every SPA SDK. An unset prop keeps the widget's own default. They are signal inputs, bound in templates the usual way.

| Prop | Type | Default | Widgets | Description |
| --- | --- | --- | --- | --- |
| `project` | `ZitadelProject` | unset | Login, Logout, Session | The handle from `configureZitadel(...)`. Wins over `projectId` and `proxyPath`. |
| `projectId` | `string` | unset | Login, Logout, Session | Project id, read only when neither a `project` handle nor a registered project is set. |
| `proxyPath` | `string` | `"/__nextgen"` | Login, Logout, Session | Same-origin path the widget calls. |
| `purpose` | `ZitadelFlowPurpose` | `"login"` | Login | Older name of `flowPurpose`, still accepted. `flowPurpose` wins when both are set. |
| `flowPurpose` | `ZitadelFlowPurpose` | `"login"` | Login | Screen to open: `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`. Also read from the `flow_purpose` query parameter. |
| `accountName` | `string` | unset | Login | Pre-fills the sign-in field, at most 254 characters and no control characters. Never submitted or looked up. Also read from the `account_name` query parameter. |
| `teamId` | `string` | unset | Login | Scopes the sign-in to one team. Also read from the `team_id` query parameter. |
| `flowName` | `string` | unset | Login | Runs the flow definition with this `name`; unset runs the project's default flow for the purpose. |
| `postSignInUrl` | `string` | unset | Login | Where to navigate after a completed sign-in. When the page's `next` query parameter names a path on the same origin, as the server SDKs' middleware sets it for a signed-out visit to a protected route, the widget returns there instead. |
| `forcePostSignInUrl` | `boolean` | `false` | Login | Navigates to `postSignInUrl` even when the page's `next` query parameter names a path, for a page that uses `next` for something of its own. |
| `postSignOutUrl` | `string` | unset | Logout, Session | Where to navigate after sign-out. |
| `resumeFlowId` | `string` or `null` | unset | Login | An existing flow's id to resume instead of starting a new flow; unset, `null` or `""` falls back to the `flow` query parameter, and an id that no longer resolves starts a new flow. |
| `variant` | `"widget"` or `"page"` | `"widget"` | Login, Session | `widget` is content-sized and paints no page chrome; `page` claims the viewport, paints the surface background and loads the brand font, and on Login focuses the first field. |
| `theme` | `"light"`, `"dark"` or `"auto"` | unset | Login, Logout, Session | Colour mode. Unset follows the tenant's branding theme on Login, then the variant default (`dark` for `page`, `auto` for `widget`); Logout defaults to `auto`. `auto` follows `prefers-color-scheme`. |
| `suppressHeader` | `boolean` | `false` | Login, Session | Visually hides the widget's own heading block while keeping it in the accessibility tree, for pages that already carry the heading. |
| `suppressPasswordToggle` | `boolean` | `false` | Login | Hides the show/hide button on password fields. |
| `heading` | `string` | `"Signed in as"` | Session | Heading text override. |
| `logoutLabel` | `string` | `"Sign out"` | Session | Logout action label override. |
| `locales` | `Record<string, Partial<Record<string, string>>>` | unset | Login | Copy overrides merged over the builtin dictionaries, keyed by primary language subtag, for example `{ en: { "identifier.title": "Welcome back" } }`. |
| `lang` | `string` | browser language | Login | BCP-47 language override. |

Each widget event reaches the callback input in the last column, which receives the event's `detail` payload.

| Widget event | Fires when | Detail | Widgets | Callback |
| --- | --- | --- | --- | --- |
| `zitadel-flow-step` | Login shows a step, the first one included. | `{ step }` | Login | `onFlowStep` |
| `zitadel-flow-input` | The visitor edits a field. | `{ name, value }` | Login | `onFlowInput` |
| `zitadel-flow-complete` | The flow reaches a terminal step. | `{ behavior, redirect_uri?, handoff_token?, handoff_token_expires_at? }` | Login | `onFlowComplete` |
| `zitadel-flow-redirect` | The widget hands the browser to an identity provider; nobody is signed in yet. | `{ redirect_url, step }` | Login | `onFlowRedirect` |
| `zitadel-flow-error` | The flow reports an error. | `{ message }` | Login | `onFlowError` |
| `zitadel-signout` | The user signs out. | `{ display, identifier }` | Logout, Session | `onSignout` |
| `zitadel-session-error` | Loading the session or signing out failed, other than with no session. | `{ status?, code?, message, phase }` | Logout, Session | `onSessionError` |

```html
<zitadel-auth-login theme="light" [onFlowComplete]="track" />
```

The widget's events are callback inputs — `onFlowStep`, `onFlowInput`, `onFlowComplete`, `onFlowRedirect`, `onFlowError` and `onSignout` — not outputs, so bind the function itself: `[onFlowComplete]="track"`. The component registers whatever a callback returns on the `zitadel-flow-complete` and `zitadel-flow-redirect` details' `waitUntil`, so an `async` callback finishes before the widget navigates; call `waitUntil` by hand only for work the callback starts after it returns.

- Protect a route with `signedIn()` and keep the sign-in page for signed-out
  visitors with `signedOut()`, both from `@zitadel/sdk-angular/router`. If the app
  renders on the server, give protected routes `renderMode: RenderMode.Client`.
  If the app uses hash routing, which `signedIn()` does not support, write a guard of your own on `ZitadelSessionService`. In any other app, do not write one.
- To start the sign-in with an account name, flow purpose or team, pass `accountName`, `flowPurpose` or `teamId` to `signIn()` or `signedIn()`, or bind them on `<zitadel-auth-login>`. The README lists the rules.

- For your own UI (navigation, account menus), read who is signed in with
  `injectSession()` in a component (it takes no arguments). In a service or a
  resolver, inject `ZitadelSessionService` and await its `settled()`. The hook's
  `status`, `session`, `error` and `isRefreshing` are signals. It reads in the
  browser only: on a server and while a component hydrates it is `loading`, which is
  unknown, not signed out, and its `error` status means no answer yet, so never
  redirect to sign-in on `error` and keep no auth state of your own. A sign-out
  in place updates every component by itself: the hook shares the session with `signOut()` and the stock session and logout
  components, so it shows their sign-out without another read. It does not read again on the flow-complete event,
  which fires before the sign-in is exchanged for the session cookie; an app
  that completes a sign-in in place and exchanges the handoff itself calls
  `refresh` once its exchange is done. It reads the project that
  the project registered in this browser page, by `provideZitadel()` or `configureZitadel()`. A mounted hook also reads
  again when the registration stores a configuration for the first time. The
  README has the result fields and the statuses.

- To show UI only to signed-in or only to signed-out visitors, use `*zitadelSignedIn` and `*zitadelSignedOut` (the `ZitadelSignedIn` and `ZitadelSignedOut` directives). They read the same session as `injectSession`, and show neither on a server, while loading or when the first read failed. They are for display only, not access control: never put private data inside them. Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.
- For an app's own UI that needs only who is signed in, read the user with the
  `injectUser()` function (it takes no arguments). It is the user view of the
  session: it shares the read of `injectSession`, loads the same way and never
  carries a token. The README has the result fields and the statuses.

To put another session store behind the hooks, the services and the guards (a
test, a story), provide the `ZITADEL_SESSION_STORE` injection token in the
application's providers.

## Read these, don't guess

This skill shows the *pattern*; it is not an API catalog and will drift. For
exact names, inputs, and props, treat the installed package as authoritative:

- `node_modules/@zitadel/sdk-angular/README.md` — the install, usage, and
  proxy/deployment notes.
- The TypeScript types / exports (`node_modules/@zitadel/sdk-angular/dist/types/public-api.d.ts`)
  — the exported symbols (`ZitadelLogin`, `ZitadelLogout`,
  `ZitadelSession`, `ZitadelSignedIn`, `ZitadelSignedOut`, `injectSession`, `configureZitadel`, `getApi`, `getZitadelConfig`, `ZitadelConfig`,
  `ZitadelProject`, `businessLocales`) and every component `input()` and
  `input()`, callbacks included. Read them before using an input you are unsure of.

## Gotchas

- **Signing in and out from your own UI.** Call `signIn()` and `signOut()`, the plain functions the
  SDK exports beside its session read, from an event handler in the browser. They are not hooks. Do
  not build the login URL or call the sessions API by hand. The README has the options.
- **Server rendering.** If your app renders on the server, mount the widget on the client only, after hydration, or pass `projectId` and `proxyPath` to the `zitadel-auth-login` wrapper as strings (it writes them as the `project-id` and `proxy-path` attributes; use those hyphenated names only on a raw `<zitadel-login>` element), because a widget that starts before its configuration arrives shows an error instead of the flow.
- **Selector is `zitadel-auth-login`, not `zitadel-login`.** The wrapper's
  selector is `zitadel-auth-login` (and `zitadel-auth-logout`,
  `zitadel-auth-session`); `<zitadel-login>` is the underlying custom element
  the wrapper renders internally — don't use it directly.
- **Production SPA deployment is not yet supported.** The same-origin
  `${proxyPath}` must be provided by your hosting platform. The dev proxy under
  Integrate covers local development only.
- **Session card export name.** `<zitadel-auth-session>` is exported as
  `ZitadelSession`.
