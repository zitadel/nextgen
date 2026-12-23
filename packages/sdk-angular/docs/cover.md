# @zitadel/sdk-angular

Angular components for the Zitadel sign-in UI, for client-side single-page apps. Each component wraps one of the Zitadel web components (`<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`) so that you can bind inputs the Angular way instead of driving a custom element by hand. It is for Angular 19 and later apps, because every prop is a signal input (`input()`), which Angular 19 made stable. The widget's events are callback inputs too, bound as `[onLoginComplete]="track"`, in apps that talk to Zitadel through a same-origin proxy.

## Main components

- {@link public-api!ZitadelLogin | ZitadelLogin} renders the sign-in and sign-up screens (`<zitadel-auth-login>`). Use it on your login page.
- {@link public-api!ZitadelLogout | ZitadelLogout} renders the sign-out widget (`<zitadel-auth-logout>`). Use it where a user ends their session.
- {@link public-api!ZitadelSession | ZitadelSession} renders the signed-in "signed in as" card with a sign-out action (`<zitadel-auth-session>`). Use it after sign-in.
- {@link public-api!ZitadelSignedIn | ZitadelSignedIn} and {@link public-api!ZitadelSignedOut | ZitadelSignedOut} show their content only while a user is signed in, or only while no user is. They are for display only and are not access control.
- {@link public-api!injectSession | injectSession} tells your own components whether a user is signed in and who, for header navigation and account menus. It returns signals.
- {@link public-api!ZitadelSessionService | ZitadelSessionService} and {@link public-api!ZitadelUserService | ZitadelUserService} are the same read as injectable services, for resolvers and your own services.
- `signedIn()` and `signedOut()`, from `@zitadel/sdk-angular/router`, are functional route guards.
- {@link public-api!provideZitadel | provideZitadel} registers the project once in `app.config.ts`, so every widget and hook reads it without a `project` input. Use it for setup.
- {@link public-api!configureZitadel | configureZitadel} builds the frozen {@link public-api!ZitadelProject | ZitadelProject} handle you pass to each component through `[project]`. Call it once per app, or let `provideZitadel()` make the call for you.
- {@link public-api!getApi | getApi} and {@link public-api!getZitadelConfig | getZitadelConfig} are the same functions every other SDK exports: the typed API client for a project handle, and the handle registered by {@link public-api!configureZitadel | configureZitadel}.
- `businessLocales` is the business copy overlay of `@zitadel/components`, re-exported so a scaffolded app can pass it as `locales` without depending on that package directly.

The types for the props, the event details and the handlers are listed under the package's type aliases and interfaces, for example {@link public-api!ZitadelProject | ZitadelProject}, {@link public-api!ZitadelConfig | ZitadelConfig} and {@link public-api!ZitadelSignInPurpose | ZitadelSignInPurpose}. {@link public-api!ZitadelLoginProps | ZitadelLoginProps}, {@link public-api!ZitadelLogoutProps | ZitadelLogoutProps} and {@link public-api!ZitadelSessionProps | ZitadelSessionProps} describe each component's inputs, the event callbacks included.

## How it works

The wrappers are standalone, compiled Angular components, not dynamic ones: there is no NgModule or provider to register, and each template is fixed at build time. A template renders the real custom element under `CUSTOM_ELEMENTS_SCHEMA`, which is why the selectors are `zitadel-auth-login`, `zitadel-auth-logout` and `zitadel-auth-session` and not the element names.

Configuration reaches the element two ways. The inputs are declared with `input()`. The `project` handle, `projectId`, `proxyPath` and `locales` are bound as DOM properties. `project-id`, `proxy-path`, `url`, `publishable-key`, `purpose`, `steps`, `first`, `offer-passkey`, `account-name`, `user-schema`, `post-sign-in-url`, `resume-attempt-id`, `variant`, `theme`, `lang` (login) and the boolean options (`suppress-header`, `suppress-password-toggle`, `force-post-sign-in-url`) are bound as attributes, so server-rendered markup carries them before hydration. An unset or empty `resumeAttemptId`, `postSignInUrl` and `postSignOutUrl` write no attribute, and an empty `proxyPath` is written as `/`. `purpose`, `steps`, `first`, `accountName` and `userSchema` are attributes too (`account-name` and `user-schema` in markup), and an unset one writes none. The standard HTML attributes land on the component tag (the host element), not on the widget inside it. Properties and callbacks are not in the server markup. The widget's `zitadel-*` events are handed to the callback inputs `onLoginStep`, `onLoginInput`, `onLoginComplete`, `onLoginRedirect`, `onLoginError` and `onSignout`, each with the event's `detail`, and what a callback returns is registered on that detail's `waitUntil`, so an `async` callback finishes before the widget navigates. The `zitadel-signout` event carries no `waitUntil`, so nothing waits for its callback. The underlying element is available from each component's `element` getter.

Importing the package registers the custom elements, but only in a browser. The element definitions exist only there; on the server the tags are plain unknown elements until the browser upgrades them. Mount the login widget on the client only, after hydration, or use a raw `<zitadel-login>` with `project-id` and `proxy-path` attributes, because a widget that starts before its configuration arrives shows an error instead of the login.

The widgets call `${proxyPath}/...` on your app's own origin, `/__nextgen` by default. In development the CLI proxy provides it; in production your hosting platform must route that path to Zitadel, and production SPA deployment is not yet supported (see the README).

## Edge runtimes

The package loads without a DOM, because the edge build of `@zitadel/components` registers no elements and does not touch `HTMLElement`. Angular's own edge support is the limit: its server rendering targets Node, and the application builder produces a bundle without Node APIs only through the experimental `ssr.platform: "neutral"` option. In an app built with that option and `conditions: ["workerd", "browser"]`, the three wrappers bundle, load and server-render inside the `edge-runtime` VM, each as its custom element tag with its attributes, and `lang` is left out when unset. Without those `conditions` the build stops with `document is not defined`, because the components root then loads Lit. The builder applies `conditions` to the browser bundle too, and the edge components build registers no elements, so that bundle does not register the widgets: the browser side of an edge deployment has not been verified.

## Where to go next

Read the [README](https://github.com/zitadel/nextgen/tree/main/packages/sdk-angular#readme) for installation, the full props and events tables and deployment notes. Start from {@link public-api!provideZitadel | provideZitadel} and {@link public-api!ZitadelLogin | ZitadelLogin}, then {@link public-api!injectSession | injectSession} for your own UI.
