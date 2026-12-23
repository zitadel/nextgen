---
name: zitadel-sdk-react
description: >-
  Integrate Zitadel authentication into an existing React app with
  `@zitadel/sdk-react`. Use when adding Zitadel login, registration, logout, or
  session handling to a client-side React / Vite SPA or a TanStack
  (Router/Start) app — wiring the `ZitadelLogin`, `ZitadelLogout`, and
  `ZitadelSession` auth-UI components into pages you already have.
---

# @zitadel/sdk-react

React wrappers around the Zitadel auth-UI web components, for client-side SPAs.

## When to use

Use this skill to wire Zitadel sign-in into a React app, new or existing, or to
change a wiring that is already there. It covers the app's code. The project,
its secret, the env files and the login configuration come from
`zitadel project create` and `zitadel deploy`: the `zitadel-add-login` skill
takes you through the whole job and sends you here for the React part.

## Install

```sh
npm install @zitadel/sdk-react@latest
```

Peer dependencies: `react >=18` and `react-dom >=18`. Requires TypeScript ≥ 5.0 (the published types use `export type *`).

## Integrate

Call `configureZitadel(...)` once before rendering and pass the returned handle
as the `project` prop. The SPA renders after configuration, so the handle is
present when the underlying web component upgrades.

```tsx
import {
  ZitadelLogin,
  ZitadelLogout,
  ZitadelSession,
  configureZitadel,
} from "@zitadel/sdk-react";

// Configure once, module scope, before rendering.
const project = configureZitadel({
  projectId: import.meta.env.VITE_ZITADEL_PROJECT_ID, // or your env source
  publishableKey: import.meta.env.VITE_ZITADEL_PUBLISHABLE_KEY,
  proxyPath: "/__nextgen", // same-origin path your deploy proxies to the backend
});

export function LoginPage() {
  return <ZitadelLogin project={project} postSignInUrl="/" />;
}

export function ProfilePage() {
  return (
    <>
      <ZitadelSession project={project} />
      <ZitadelLogout project={project} postSignOutUrl="/login" />
    </>
  );
}
```

- Without a `purpose` the sign-in screen opens; set `"register"` on a sign-up page.
- `postSignInUrl` / `postSignOutUrl` are where the widget sends the user after
  the sign-in or sign-out.
- The widget's `zitadel-*` events reach you as the `on*` callbacks listed under
  Widget props and events.
- For your own UI (navigation, account menus), read who is signed in with the
  `useSession()` hook (it takes no arguments). A route guard or loader is not a
  component: there, await `sessionStore().settled()` in the browser. It reads in
  the browser only: on a server and during hydration it is `loading`, which is
  unknown, not signed out, and its `error` status means no answer yet, so never
  redirect to sign-in on `error` and keep no auth state of your own. A sign-out
  in place updates every component by itself: the hook shares the session with `signOut()` and the stock session and logout
  components, so it shows their sign-out without another read. It does not read again on the `zitadel-login-complete` event,
  which fires before the sign-in is exchanged for the session cookie; an app
  that completes a sign-in in place and exchanges the handoff itself calls
  `refresh` once its exchange is done. It reads the project that
  `configureZitadel()` set up in this browser page. A mounted hook also reads
  again when `configureZitadel()` stores a configuration for the first time. The
  README has the result fields and the statuses.
- To show UI only to signed-in or only to signed-out visitors, use `ZitadelSignedIn` and `ZitadelSignedOut` from `@zitadel/sdk-react`. They read the same session as `useSession`, and show neither on a server, while loading or when the first read failed. They are for display only, not access control: never put private data inside them. Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.
- For an app's own UI that needs only who is signed in, read the user with the
  `useUser()` hook (it takes no arguments). It is the user view of the session:
  it shares the read of `useSession`, loads the same way and never carries a
  token. The README has the result fields and the statuses.

### Local development

The widgets call `/__nextgen` on the app's own origin, so the Vite dev server
forwards that path to Zitadel. Merge this into the app's `vite.config.*`,
beside what it already holds:

```ts
import { defineConfig, loadEnv } from "vite";

// The Zitadel server the env files name: `zitadel project create` writes ZITADEL_URL.
// Only `vite dev` forwards to it, so a build or test run without the env files
// (CI, a fresh clone, a host) falls back to the local server's address.
const zitadelUrl = new URL(
  loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_URL || "http://localhost:8080",
).origin;

// A plain forward that adds no credential (the browser sends the publishable
// key itself). X-Forwarded-Prefix tells the server its issuer lives under the prefix.
const toZitadel = (rewrite: (path: string) => string) => ({
  target: zitadelUrl,
  changeOrigin: true,
  xfwd: true,
  headers: { "X-Forwarded-Prefix": "/__nextgen" },
  rewrite,
});

export default defineConfig({
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      "/__nextgen": toZitadel((path) => path.replace(/^\/__nextgen/, "").replace(/^(?!\/)/, "/")),
      // RFC 8414 puts the well-known segment before the issuer's path.
      "/.well-known/oauth-authorization-server/__nextgen": toZitadel((path) =>
        path.replace("/__nextgen", ""),
      ),
    },
  },
});
```

- `strictPort` keeps the dev server on the port whose origin the project
  admits (`--origin` of `project create`); a server that moves to another port
  is refused.
- `.env.local` holds `VITE_ZITADEL_PROJECT_ID` and
  `VITE_ZITADEL_PUBLISHABLE_KEY` when the project was created with
  `--public-prefix VITE_`. The publishable key is safe in a browser bundle;
  `ZITADEL_PROJECT_SECRET` is not, so never give it a `VITE_` name.

## Widget props and events

`ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` take the props below, spelled the same in every SPA SDK. An unset prop keeps the widget's own default.

| Prop | Type | Default | Widgets | Description |
| --- | --- | --- | --- | --- |
| `project` | `ZitadelProject` | unset | Login, Logout, Session | The handle from `configureZitadel(...)`. Wins over `projectId` and `proxyPath`. |
| `projectId` | `string` | unset | Login, Logout, Session | Project id, read when no `project` handle is passed. |
| `proxyPath` | `string` | `"/__nextgen"` | Login, Logout, Session | Same-origin path the widget calls. |
| `purpose` | `"login"` or `"register"` | unset | Login | Screen to open. Unset reads the `purpose` query parameter of the page, and then opens the sign-in screen. |
| `steps` | `"one"` or `"two"` | `"two"` | Login | Asks for the login name and the password on one screen or on two. |
| `first` | `"password"` or `"passkey"` | `"password"` | Login | The way to sign in that is offered first where the project allows both. |
| `offerPasskey` | `boolean` | `false` | Login | Asks people who signed in with a password and have no passkey yet to add one. They can skip it. |
| `solveCaptcha` | `() => Promise<string>` | unset | Login | Resolves with the token of the project's own captcha, such as Cloudflare Turnstile. Zitadel's own captcha needs no function. |
| `userSchema` | `string` | unset | Login | The user schema a new account gets, by its file name in `.zitadel/schemas`. Needed only in a project with several. |
| `postSignInUrl` | `string` | unset | Login | Where to navigate after a completed sign-in. When the page's `next` query parameter names a path on the same origin, as the server SDKs' middleware sets it for a signed-out visit to a protected route, the widget returns there instead. |
| `forcePostSignInUrl` | `boolean` | `false` | Login | Navigates to `postSignInUrl` even when the page's `next` query parameter names a path, for a page that uses `next` for something of its own. |
| `postSignOutUrl` | `string` | unset | Logout, Session | Where to navigate after sign-out. |
| `resumeAttemptId` | `string` or `null` | unset | Login | The id of a sign-in to resume instead of starting a new one; unset, `null` or `""` falls back to the `sign_in` query parameter, and a sign-in that is over starts a new one. |
| `variant` | `"widget"` or `"page"` | `"widget"` | Login, Session | `widget` is content-sized and paints no page chrome; `page` claims the viewport, paints the surface background and loads the brand font, and on Login focuses the first field. |
| `theme` | `"light"`, `"dark"` or `"auto"` | unset | Login, Logout, Session | Colour mode. Unset follows the tenant's branding theme on Login, then the variant default (`dark` for `page`, `auto` for `widget`); Logout defaults to `auto`. `auto` follows `prefers-color-scheme`. |
| `suppressHeader` | `boolean` | `false` | Login, Session | Visually hides the widget's own heading block while keeping it in the accessibility tree, for pages that already carry the heading. |
| `suppressPasswordToggle` | `boolean` | `false` | Login | Hides the show/hide button on password fields. |
| `heading` | `string` | `"Signed in as"` | Session | Heading text override. |
| `logoutLabel` | `string` | `"Sign out"` | Session | Logout action label override. |
| `locales` | `Record<string, Partial<Record<string, string>>>` | unset | Login | Copy overrides merged over the builtin dictionaries, keyed by primary language subtag, for example `{ en: { "identifier.title": "Welcome back" } }`. |
| `lang` | `string` | browser language | Login | BCP-47 language override. |

Each widget event reaches the callback in the last column, which receives the event's `detail` payload.

| Widget event | Fires when | Detail | Widgets | Callback |
| --- | --- | --- | --- | --- |
| `zitadel-login-step` | The login shows a step, the first one included. | `{ step }` | Login | `onLoginStep` |
| `zitadel-login-input` | The visitor edits a field. | `{ name, value }` | Login | `onLoginInput` |
| `zitadel-login-complete` | The sign-in succeeded. | `{ behavior, redirect_uri?, handoff_token?, handoff_token_expires_at? }` | Login | `onLoginComplete` |
| `zitadel-login-redirect` | The widget hands the browser to an identity provider; nobody is signed in yet. | `{ redirect_url, step }` | Login | `onLoginRedirect` |
| `zitadel-login-error` | The sign-in failed. | `{ message }` | Login | `onLoginError` |
| `zitadel-signout` | The user signs out. | `{ display, identifier }` | Logout, Session | `onSignout` |

```tsx
<ZitadelLogin project={project} theme="light" onLoginComplete={(detail) => track(detail)} />
```

When your callback for `zitadel-login-complete` or `zitadel-login-redirect` returns a promise, the widget waits for it to settle (up to two seconds) before it navigates. Nothing waits for a `zitadel-signout` callback, because that event carries no `waitUntil`.

## Read these, don't guess

This skill is the integration **pattern**, not an API catalog — exact names,
props, and defaults are authoritative only at the source. Before relying on a
specific prop or export, read:

- `node_modules/@zitadel/sdk-react/README.md` — the installed package's own docs.
- The package's TypeScript types (`node_modules/@zitadel/sdk-react/dist/index.d.ts`
  and its re-exported `@zitadel/sdk-core/types`) — the authoritative list of
  exported components, props, and event-detail shapes.

Discover from those rather than assuming; the package and this skill version
independently and a hardcoded API list here would drift.

## Gotchas

- **Protecting a route.** Protect a route with `signedIn()` and keep the sign-in page for signed-out
  visitors with `signedOut()`, both from `@zitadel/sdk-react`, as the route's `loader` (`clientLoader` in React Router's framework mode, with `clientLoader.hydrate = true` when the route has a server `loader`). In any other
  app, do not write a guard of your own for this. Use path routing; hash routing is not supported.
- **Signing in and out from your own UI.** Call `signIn()` and `signOut()`, the plain functions the
  SDK exports beside its session read, from an event handler in the browser. They are not hooks. Do
  not build the login URL or call the sessions API by hand. The README has the options.
- **Server rendering.** If your app renders on the server, mount the widget on the client only, after hydration, or pass `projectId` and `proxyPath` to the `ZitadelLogin` wrapper as strings (it writes them as the `project-id` and `proxy-path` attributes; use those hyphenated names only on a raw `<zitadel-login>` element), because a widget that starts before its configuration arrives shows an error instead of the login. React 19 does not apply an object property such as `project` while hydrating a server-rendered custom element, so on a server-rendered page pass `projectId` and `proxyPath` as strings instead of a `project` handle.
- **TypeScript ≥ 5.0 required** — the published types use `export type *`, which
  older TypeScript cannot parse.
- **Browser web components.** These wrap browser web components that only start
  in the browser. A server render emits a bare element, so follow the
  server-rendering gotcha above: string `projectId` and `proxyPath` may be
  server-rendered, while an object such as `project` is client-only because
  React 19 does not apply object properties while hydrating.
- **Same-origin proxy.** The widgets call `${proxyPath}/…` same-origin (default
  `/__nextgen`). Your deployment must proxy that path to the Zitadel backend.
  Production SPA deployment is not yet fully supported — see
  [ADR 036](https://github.com/zitadel/nextgen/blob/main/docs/adrs/036-api-credential-planes.md)
  and [zitadel/nextgen#560](https://github.com/zitadel/nextgen/issues/560). The
  dev proxy under Integrate covers local development.
- **Local dev without a proxy.** You can point `proxyPath` straight at the
  backend cross-origin, e.g. `proxyPath: "http://localhost:8080"` (the
  `zitadel start` default port).
- **Configure before render.** Build the handle with `configureZitadel(...)` at
  module scope and pass it as `project`, so it is set when the element upgrades.
