# @zitadel/sdk-angular

Angular components for the Zitadel auth UI, for client-side SPAs.

## Installation

```bash
pnpm add @zitadel/sdk-angular@latest
```

## Requirements

Peer dependencies: `@angular/core` and `@angular/common`, both `>=19`, the first release where signal inputs are stable. `@angular/router` `>=19` is an optional peer: only the route guards in `@zitadel/sdk-angular/router` need it. Every prop, the event callbacks included, is a signal input (`input()`), so you bind them all with the same template syntax as any input.

Edge support follows Angular's own: its server rendering targets Node, and the application builder produces a bundle without Node APIs only through the experimental `ssr.platform: "neutral"` option. In an Angular 22.2.3 app built with that option and `conditions: ["workerd", "browser"]`, the three wrappers bundle, load and server-render inside the `edge-runtime` VM, each as its custom element tag with its attributes. The package's tests cover the built package in that VM with the Angular linker applied, as a consumer's build applies it: they load it without a DOM, render each widget by its tag name, and check the attributes written into the login markup and that `lang` is left out when unset. Without those `conditions` the build stops while extracting routes with `document is not defined`, because the components root then loads Lit. The builder applies `conditions` to the browser bundle too, and the edge build of `@zitadel/components` registers no elements, so that bundle does not register the widgets; the browser side of an edge deployment has not been verified.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

## Setup

Register the project once, in the application's providers. Every widget and hook then reads it without a `project` input or any option:

```ts
// app.config.ts
import type { ApplicationConfig } from '@angular/core';
import { provideZitadel } from '@zitadel/sdk-angular';

export const appConfig: ApplicationConfig = {
  providers: [provideZitadel({ projectId: '…', proxyPath: '/__nextgen' })],
};
```

`provideZitadel()` registers the project when the application injector is created, before the first component renders, so `injectSession()`, `injectUser()` and the widgets all see it from the first render, including in lazy-loaded routes. It takes the same options as `configureZitadel()` with the same defaults. The `proxyPath` defaults to `/__nextgen`.

```ts
import { Component } from '@angular/core';
import { ZitadelLogin } from '@zitadel/sdk-angular';

@Component({
  standalone: true,
  imports: [ZitadelLogin],
  template: `<zitadel-auth-login postSignInUrl="/" />`,
})
export class LoginPage {}
```

`<zitadel-auth-logout postSignOutUrl="/login" />` needs no project input either.

## Passing the project explicitly

`configureZitadel`, `getApi` and `getZitadelConfig` are the same functions the other SDKs export. `configureZitadel({ ... })` returns the frozen project handle, and a second call with another project does not switch the page: `configureZitadel` is write-once, so it logs a warning and returns the first handle.

```ts
import { Component } from '@angular/core';
import { ZitadelLogin, configureZitadel } from '@zitadel/sdk-angular';

const project = configureZitadel({ projectId: '…', proxyPath: '/__nextgen' });

@Component({
  standalone: true,
  imports: [ZitadelLogin],
  template: `<zitadel-auth-login [project]="project" postSignInUrl="/" />`,
})
export class OtherLoginPage {
  project = project;
}
```

`<zitadel-auth-logout [project]="project" postSignOutUrl="/login" />` works the same way.

`<zitadel-auth-login>` also takes `resumeFlowId`, an existing flow to resume instead of starting a new one; unset, `null` or `""` falls back to the `flow` query parameter.

The signed-in session card is `<zitadel-auth-session>` (exported as `ZitadelSession`).

> The wrapper uses the selector `zitadel-auth-login` (not `zitadel-login`) because
> the latter is the underlying custom element the component renders internally.

## Widget props and events

`ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` take the props below as signal inputs (`input()`), spelled the same in every SPA SDK. An unset prop keeps the widget's own default. The exported `ZitadelLoginProps`, `ZitadelLogoutProps` and `ZitadelSessionProps` types describe these inputs and the event callbacks below, and a unit test fails when they and a component's inputs differ.

| Prop | Type | Default | Widgets | Description |
| --- | --- | --- | --- | --- |
| `project` | `ZitadelProject` | unset | Login, Logout, Session | The handle from `configureZitadel(...)`. Wins over `projectId` and `proxyPath`. |
| `projectId` | `string` | unset | Login, Logout, Session | Project id, read only when neither a `project` handle nor a registered project is set. |
| `proxyPath` | `string` | `"/__nextgen"` | Login, Logout, Session | Same-origin path the widget calls. |
| `purpose` | `ZitadelFlowPurpose` | `"login"` | Login | Older name of `flowPurpose`, still accepted. `flowPurpose` wins when both are set. |
| `flowPurpose` | `ZitadelFlowPurpose` | unset | Login | Screen to open: `login`, `register`, `recovery`, `profiling`, `reauth` or `link_account`. Also read from the `flow_purpose` query parameter. |
| `accountName` | `string` | unset | Login | Pre-fills the sign-in field, at most 254 characters and no control or bidirectional control characters. Never submitted or looked up. Also read from the `account_name` query parameter. |
| `teamId` | `string` | unset | Login | Scopes the sign-in to one team, at most 128 characters and no control or bidirectional control characters. Also read from the `team_id` query parameter. |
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

`accountName`, `flowPurpose` and `teamId` start the sign-in the way the URL parameters of the same meaning do. The widget reads `account_name`, `flow_purpose` and `team_id` from the page's query string, as it reads `next`. A prop wins over the parameter of the same meaning, and an invalid parameter value is ignored. A `purpose` that is set, `login` included, wins over the `flow_purpose` query parameter; when it is unset, the parameter decides. Only `login` and `register` run on the default flow, and a purpose from the URL that the project has no flow for falls back to the page's own `purpose`. The widget sends `accountName` as the flow's `hint.login_name`, `flowPurpose` as its `purpose` and `teamId` as its `hint.team_id`, and pre-fills the identifier field. It never submits the account name for the visitor and never looks it up. An authorization request's own login hint takes precedence over `accountName`. `purpose` is the older name of `flowPurpose`; it still works, and `flowPurpose` wins when both are set.

**Security:** the account name is visible in the URL, in logs and in browser history. It carries no secret and the server never trusts it, so pass an address and never a password or token.

Each widget event reaches your code through the callback input named in the last column, which receives the event's `detail` payload. They are inputs, not outputs, so bind the function itself and not a call: `[onFlowComplete]="track"`.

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

The `zitadel-flow-complete` and `zitadel-flow-redirect` details carry a `waitUntil(promise)`, and the component already registers whatever your callback returns on it: an `async` callback finishes before the widget navigates, for at most two seconds, exactly as in the React, Solid, Svelte, Vue and Qwik SDKs. Nothing waits for a `zitadel-signout` callback, because that event carries no `waitUntil`. Call `waitUntil` by hand only for work your callback starts after it returns.

## Reading the session in your own UI

`injectSession()` reads whether a user is signed in, and who, for an app's own UI. Use it in components, for header navigation and account menus, where the stock `ZitadelSession` card is not enough. In a service or a resolver, inject `ZitadelSessionService` ([below](#injectable-services)). To protect a route, use the [route guards](#protecting-routes). It binds the framework's reactivity to `sessionStore`. The first component that uses it asks the server, with the same `GET /projects/{project_id}/sessions/me` read that the `ZitadelSession` card performs, and every component that uses the hook shares that one read, so a header, a menu and a profile link cause one request. The answer is kept for the rest of the page's life, so a component that mounts later reuses it instead of asking again; the store reads again on `refresh`, when another tab of the site signs in or out with the components or `signOut()`, when the Back button restores the page and once `configureZitadel()` supplies a missing project. A failed read is kept until one of these reads again. A mounted hook also reads again by itself when `configureZitadel()` stores a configuration for the first time, so a hook that showed `session.no_project` moves to its real answer, and it shows a sign-out by `signOut()` or the stock components at once.

```ts
import { Component } from '@angular/core';
import { injectSession } from '@zitadel/sdk-angular';

@Component({
  selector: 'app-account-menu',
  template: `
    @switch (session.status()) {
      @case ('loading') {}
      @case ('error') { <span role="alert">Session unavailable</span> }
      @case ('authenticated') {
        <a href="/profile">{{ session.session()?.display ?? session.session()?.identifier ?? 'Account' }}</a>
      }
      @default { <a href="/login">Sign in</a> }
    }
  `,
})
export class AccountMenu {
  protected readonly session = injectSession();
}
```

Call it in an injection context. In a component, the subscription ends when the component is destroyed, through `DestroyRef`. In a route guard, a resolver, or a service provided in the root or a route, calls share one subscription per environment injector, which ends when that injector is destroyed (for the root injector, with the app). `status`, `session`, `error` and `isRefreshing` are read-only signals.

The project and proxy path come from `provideZitadel()` or `configureZitadel()`, and the proxy path falls back to `/__nextgen`. Without any project id the snapshot is an `error` with the code `session.no_project`, which is a misconfiguration and not a signed-out visitor. The result holds the snapshot's fields and `refresh`:

| Field | Meaning |
| --- | --- |
| `status` | `loading`, `authenticated`, `unauthenticated` or `error`. The server may add values, so handle an unknown one with a default branch. |
| `session` | The signed-in user: `userId`, `identifier`, `identifierProperty` and `display`. It is `null` unless `status` is `authenticated`, and it never carries a token, because the token is an `HttpOnly` cookie that client code cannot read. |
| `error` | `null`, or `{ code, message }` for the latest failed read. `session.no_project` means no project id is known; `session.read_failed` means the server answered something other than a session or a signed-out answer, for example through a misrouted proxy. |
| `isRefreshing` | Whether a read is running while the last answer stays visible. |
| `refresh()` | Reads the session again and updates every component that uses the hook. It resolves with the snapshot of the newest read, which can be a read that started after this call, and it never rejects. A failed read resolves with a snapshot whose `error` is set, and the earlier answer stays visible. |

On a server, and in a component while it hydrates, the hook reports the `loading` status and reads nothing, so the first client render matches the server markup. Called in a root service, a guard or a resolver it has no render to wait for, so it can already show the answer while the page hydrates. Treat `loading` as unknown, not as signed out. A failed read does not mean signed out either: the `error` status means no answer exists yet, and a later failed refresh keeps the last answer and reports `error` beside it, so signed-in UI does not vanish on a transient failure. Do not redirect to the sign-in page on `error`.

Sign-in and sign-out navigate (`postSignInUrl`, `postSignOutUrl`), and the next page load reads the session again. A sign-out in place updates every component by itself: the hook shares the session with `signOut()` and with the stock session and logout components, so it shows their sign-out without another read. The hook does not read again on the flow-complete event, which fires before the sign-in is exchanged for the session cookie. An app that completes a sign-in in place and exchanges the handoff itself calls `refresh` once its exchange is done.

Outside components in the browser, `sessionStore()` returns the same shared read: `settled()` resolves with the newest answer once no read is running, and `refresh()` reads again. In Angular code, inject `ZitadelSessionService` and call its `settled()` instead of calling `sessionStore()`. On a server it reads nothing: `settled()` and `refresh()` resolve with `loading` at once, so a guard or loader that runs on the server reads the session with a server-side read instead.

## Signing in and signing out

Reading the session is a hook, and doing something with it is a function. `signIn` and `signOut` are plain functions: call them from an event handler or any other code in the browser. They are not hooks and need no component. On a server `signIn` throws and `signOut` rejects.

```ts
import { signIn, signOut } from "@zitadel/sdk-angular";

signIn({ redirectTo: "/reports" });

await signOut({ redirectTo: "/" });
```

`signIn({ redirectTo, loginPath })` sends the browser to `loginPath`, which is `/login` unless you pass another, with `?next=<redirectTo>` when you pass `redirectTo`. `ZitadelLogin` on that page returns to the path after sign-in, if it has a `postSignInUrl`. `loginPath` must be on your app's own origin, and includes your base path if the app has one, as in `/app/login`. The `loginPath` of the `signedIn()` guard is a router URL instead and leaves the base path out, as in `/login`. `redirectTo` must be a path on your app's own origin, such as `/reports?tab=open`; anything else throws and nothing is navigated.

`signIn({ redirectTo, loginPath, accountName, flowPurpose, teamId })` also puts `accountName`, `flowPurpose` and `teamId` on the login URL as the `account_name`, `flow_purpose` and `team_id` query parameters, next to `next`. Omitted options add nothing. An invalid `flowPurpose`, `accountName` or `teamId` is refused with the error code `E_ZITADEL_NAVIGATION_REFUSED`, and nothing is navigated; the message never holds the account name. For example, `signIn({ accountName: "ada@example.com", flowPurpose: "register" })` goes to `/login?account_name=ada%40example.com&flow_purpose=register`.

`signOut({ redirectTo })` revokes the session in the project of `configureZitadel()`, and then navigates to `redirectTo` when you pass one. When it ends a session, it tells the other tabs of the site as `ZitadelLogout` does and fires `zitadel-signout` on `document`. A user who is already signed out counts as success and gets no event, unless the page still showed that user: then the event fires once. Unless `redirectTo` leaves the page, the session hooks and a mounted `ZitadelSession` or `ZitadelLogout` then show the user as signed out. `configureZitadel()` must have run on the page that calls `signOut`, not only on the login page, otherwise the promise rejects. If the server does not answer a request within 10 seconds, the promise rejects and nothing is navigated. A `redirectTo` that is not an http or https target is refused before the session is touched. Calls made at the same time share one request and only one fires the event.

## Reacting to sign-in and sign-out

Subscribing is a function too. `onSignedIn(callback)` and `onSignedOut(callback)` call your code when the user signs in or out while the page is open, and each returns the function that stops listening. They are not hooks and need no component.

```ts
import { onSignedIn, onSignedOut } from "@zitadel/sdk-angular";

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

`*zitadelSignedIn` shows its element only while a user is signed in, and `*zitadelSignedOut` only while no user is signed in. They are the structural directives `ZitadelSignedIn` and `ZitadelSignedOut`, and they take no inputs.

```ts
import { Component } from '@angular/core';
import { ZitadelSignedIn, ZitadelSignedOut } from '@zitadel/sdk-angular';

@Component({
  selector: "app-header",
  imports: [ZitadelSignedIn, ZitadelSignedOut],
  template: `
    <a *zitadelSignedIn href="/profile">Profile</a>
    <a *zitadelSignedOut href="/login">Sign in</a>
  `,
})
export class Header {}
```

They read the same session as `injectSession()`. Neither shows anything on the server, while the session is loading or when the first read failed. To render those states, use `injectSession()`. A session that is revoked elsewhere shows after `refresh()` or a reload.

They are for display only and are not access control. Do not put private data inside them, and protect pages and data on the server.

Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login page.

Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.

## Reading the signed-in user

`injectUser()` reads who is signed in, for an app's own UI that needs only the user. It is the user view of the session: it shares the read of `injectSession()` so a page that uses both causes one request, and it never carries a token. It keeps its answer for the rest of the page's life, as the session hook does, and it reads again whenever the session hook does. The result holds `status`, which is `loading`, `authenticated`, `unauthenticated` or `error`; `user`, the client-safe identity or `null`; `error`; `isRefreshing`; and `refresh()`, which reads the session again and updates every component that uses the hook. Call it in an injection context; `status`, `user`, `error` and `isRefreshing` are read-only signals, read as `user.status()`. `loading` means unknown and `error` means no answer yet, and neither means signed out.

```ts
import { Component } from '@angular/core';
import { injectUser } from '@zitadel/sdk-angular';

@Component({
  selector: 'app-greeting',
  template: `
    @if (user.status() === 'authenticated') {
      <p>Hello, {{ user.user()?.display ?? user.user()?.identifier }}</p>
    }
  `,
})
export class Greeting {
  protected readonly user = injectUser();
}
```

## Changing your own account

The `injectMy<Resource>` functions read the signed-in user's own data, such as `injectMyProfile()`, `injectMySessions()`, `injectMyPasskeys()`, `injectMyConsents()` and `injectMyAccessTokens()`. Call them in an injection context. Each one returns its actions beside `refresh()`. An action is a plain function, and a successful action reads its data again, so every component that uses the function shows the change.

- `injectMyProfile()` returns `update(fields)`.
- `injectMySessions()` returns `signOut(id)`.
- `injectMyPasskeys()` returns `rename(id, name)` and `remove(id, options?)`.
- `injectMyConsents()` returns `remove(id)`.
- `injectMyAccessTokens()` returns `remove(id)`.

Passkey `remove(id, { authAttemptId? })` needs an `authAttemptId` that your backend creates with a project secret, unless the user signed in within the last 15 minutes. Adding a passkey is not an action yet.

An action that fails throws an error whose `code` is one of these. `E_ZITADEL_ACTION_NO_PROJECT` means no project is configured. `E_ZITADEL_ACTION_INVALID_ARGUMENT` means an argument is empty. `E_ZITADEL_ACTION_UNAUTHENTICATED` means nobody is signed in. `E_ZITADEL_ACTION_FAILED` means the server refused the action, and the error's `cause` says why.

## Injectable services

`ZitadelSessionService` and `ZitadelUserService` are the same read as injectable services. Both are `providedIn: 'root'`, so you register nothing.

```ts
import { inject } from '@angular/core';
import type { ResolveFn } from '@angular/router';
import { ZitadelSessionService } from '@zitadel/sdk-angular';

export const displayName: ResolveFn<string | null> = async () => {
  const { session } = await inject(ZitadelSessionService).settled();
  return session?.display ?? null;
};
```

| Member | `ZitadelSessionService` | `ZitadelUserService` |
| --- | --- | --- |
| `status`, `error`, `isRefreshing` | read-only signals, as in the table above | the same |
| the identity | `session` signal | `user` signal |
| `refresh()` | reads again and resolves with the session snapshot | reads again and resolves with the user snapshot |
| `settled()` | resolves with the newest session snapshot, and reads first if there is none | the same, with the user snapshot |

Code that cannot continue on `loading` awaits `settled()`. On a server the signals are `loading`. In a server-rendered page they start as `loading`, but a routed page can already see the answer while it hydrates ([details](#server-rendering)).

### Providing another session store

The services, the guards, `injectSession()` and `injectUser()` (not the `injectMy*` functions) take their store from the `ZITADEL_SESSION_STORE` injection token. Without a provider it is the store that `sessionStore()` returns. To put another store behind all of them, for example in a test or a Storybook story, provide the token in the application's providers. The widgets do not read it.

```ts
import { ZITADEL_SESSION_STORE } from '@zitadel/sdk-angular';

providers: [{ provide: ZITADEL_SESSION_STORE, useFactory: createMyStore }];
```

## Protecting routes

The guards come from `@zitadel/sdk-angular/router`, which needs `@angular/router`.

```ts
import type { Routes } from '@angular/router';
import { signedIn, signedOut } from '@zitadel/sdk-angular/router';

export const routes: Routes = [
  { path: 'login', component: LoginPage, canActivate: [signedOut({ redirectTo: '/profile' })] },
  { path: 'profile', component: ProfilePage, canActivate: [signedIn()] },
  { path: 'admin', canActivateChild: [signedIn()], children: adminRoutes },
];
```

| Session | `signedIn({ loginPath, accountName, flowPurpose, teamId })` | `signedOut({ redirectTo })` |
| --- | --- | --- |
| Signed in | Opens the route. | Reads the session again, then redirects to `redirectTo`, `/` by default. Opens the route if the URL carries `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account`, or if the redirect leads back to it. |
| Signed out | Redirects to `loginPath`, `/login` by default, with the requested page in `?next=`. `<zitadel-auth-login>` returns there if it has a `postSignInUrl` and the flow finishes on the page. | Opens the route. |
| Unknown, because the read failed twice | Fails the navigation with an error. It never redirects to the sign-in page. A visitor who was signed in before the reads started to fail keeps the route. | Opens the route. |

`signedIn({ loginPath, accountName, flowPurpose, teamId })` takes the same three options as `signIn()`, next to `loginPath`, and passes them on the login URL the same way when it redirects a signed-out visitor.

A guard reads once more when the kept answer is a failed read, so an outage does not lock the visitor out after it ends. After a failed navigation the router puts the last working URL back in the address bar. To show your own page and keep the requested URL, redirect from the router's error handler:

```ts
provideRouter(
  [...routes, { path: 'unavailable', component: UnavailablePage }],
  withNavigationErrorHandler((error) => {
    if (error.url.startsWith('/unavailable')) {
      return;
    }
    return new RedirectCommand(
      inject(Router).createUrlTree(['/unavailable'], { queryParams: { from: error.url } }),
    );
  }),
);
```

Keep the sign-in route outside the routes that `signedIn()` guards, or the guard cancels the navigation and reports the mistake to Angular's `ErrorHandler`. An option that is not acceptable is reported the same way, with `E_ZITADEL_NAVIGATION_REFUSED`.

If the app renders on the server, it needs Angular's server routing to use `signedIn()`. Give each protected route `renderMode: RenderMode.Client` in `app.routes.server.ts`. The session is read in the browser, so `signedIn()` throws on a server with `signedIn() cannot protect "/profile" during server rendering`. A new SSR app prerenders every route by default, so without this setting `ng build` fails with that error:

```ts
import { RenderMode, type ServerRoute } from '@angular/ssr';

export const serverRoutes: ServerRoute[] = [
  { path: 'profile', renderMode: RenderMode.Client },
  { path: 'admin/**', renderMode: RenderMode.Client },
  { path: '**', renderMode: RenderMode.Server },
];
```

A guard decides what the router shows. It does not protect data, so your API must still authorize each request.

Use path routing; hash routing is not supported. With `withHashLocation()`, `signedIn()` throws.

## Standard HTML attributes

The Angular components are tags (`zitadel-auth-login`, `zitadel-auth-logout` and `zitadel-auth-session`), and a tag already carries the standard HTML attributes: put `class`, `style`, `id`, `data-*` or `aria-*` on it and Angular applies them to the tag, the host element, not to the widget inside it. A host `id` or `class` therefore never reaches the `<zitadel-login>`, `<zitadel-logout>` or `<zitadel-session>` element.

```html
<zitadel-auth-login class="login" data-testid="login" aria-label="Sign in" />
```

## Server rendering

If your app renders on the server, mount the widget on the client only, after hydration, or pass `projectId` and `proxyPath` to the `zitadel-auth-login` wrapper as strings (it writes them as the `project-id` and `proxy-path` attributes; use those hyphenated names only on a raw `<zitadel-login>` element), because a widget that starts before its configuration arrives shows an error instead of the flow. The server markup also carries the `url` and `publishable-key` of a `project` handle (the key is browser-safe), the `flowPurpose`, `accountName` and `teamId` props, the `variant`, `theme`, `lang`, `heading` and `logoutLabel` props and the `suppressHeader`, `suppressPasswordToggle` and `forcePostSignInUrl` flags as attributes, in every SDK alike. An unset, empty or `null` `resumeFlowId`, `postSignInUrl` and `postSignOutUrl` write no attribute, a `false` flag writes none, and an empty `proxyPath` is written as `/`.

The signals of `ZitadelSessionService` and `ZitadelUserService` are shared by the whole application, so a hydrating page shows the answer in its first render if the answer arrived before that render. If a page must hydrate with the server's `loading` markup, use `injectSession()` or `injectUser()` in its component.

## Serving under a base path

If the app is served under a base path such as `/base`, put the base in front of `postSignInUrl` and `postSignOutUrl`. The widgets navigate to them as written, so a bare `/` leaves the base. `proxyPath` stays `/__nextgen`.

Without a base path:

```html
<zitadel-auth-login postSignInUrl="/" />
```

Under `/base`:

```html
<zitadel-auth-login postSignInUrl="/base/" />
```

## Proxying to the backend (deployment)

The widgets call `${proxyPath}/…` same-origin (default `/__nextgen`). In
production the same-origin path must come from your hosting platform — until
the CLI can scaffold those configs, **production SPA deployment is not yet
supported**; see
[ADR 036](https://github.com/zitadel/nextgen/blob/main/docs/adrs/036-api-credential-planes.md)
and [zitadel/nextgen#560](https://github.com/zitadel/nextgen/issues/560). The
CLI dev proxy covers local development.

For local development you can also skip the proxy and point `proxyPath`
straight at the backend (cross-origin), e.g. `proxyPath: "http://localhost:8080"`
(the `zitadel start` local runtime default port).

## Testing

To test an app that uses this SDK end to end, against a real local Zitadel server, use [`@zitadel/testing`](https://github.com/zitadel/nextgen/tree/main/packages/testing#readme) ([guide](https://preview.zitadel.com/docs/guides/test-your-app)).
