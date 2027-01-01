# @zitadel/sdk-react

React components and hooks for the Zitadel sign-in UI in a client-side SPA. The components wrap the framework-agnostic `<zitadel-login>`, `<zitadel-logout>` and `<zitadel-session>` web components, so a React app gets real components with typed props and callbacks instead of raw custom elements. It is for developers building a Vite, Create React App or similar single-page app that signs users in through Zitadel.

## Main components

- {@link configureZitadel} builds the project handle (project id and proxy path) once, before rendering. Pass the result as the `project` prop.
- {@link ZitadelLogin} renders the sign-in screens. Use it on your login route.
- {@link ZitadelLogout} renders the sign-out control. Use it in your account menu or profile page.
- {@link ZitadelSession} renders the signed-in "signed in as" card with a sign-out action.
- {@link ZitadelSignedIn} and {@link ZitadelSignedOut} show their content only while a user is signed in, or only while no user is. They are for display only and are not access control.
- {@link useSession} tells your own components whether a user is signed in and who, for header navigation, account menus and other UI.
- {@link signedIn} and {@link signedOut} are route guards for React Router's `loader`. {@link signedIn} sends a signed-out visitor to the sign-in route, and {@link signedOut} sends a signed-in visitor away from it.
- {@link sessionStore} reads the same session outside components in the browser; on a server it reads nothing and stays `loading`.
- {@link businessLocales} is a copy overlay you can pass as the `locales` prop of {@link ZitadelLogin}.

## How it works

The wrappers are built with `createComponent` from `@lit/react` when the module loads, so they are real React components that forward a `ref` to the underlying element. The `project` handle is bound as a DOM property, and each `zitadel-*` widget event reaches your callback (`onLoginStep`, `onLoginComplete`, `onSignout`, ...) as its `detail` payload. When a callback for `zitadel-login-complete` or `zitadel-login-redirect` returns a promise, the widget waits for it (up to two seconds) before it navigates. Nothing waits for an `onSignout` callback.

On the server, the wrappers write `project-id`, `proxy-path`, `url`, `publishable-key`, `variant`, `theme`, `lang` and the boolean options into the markup as attributes, because a widget that starts before its configuration arrives shows an error instead of the login. The `project` handle is a property, and React 19 does not apply an object property while hydrating a server-rendered custom element, so on a server-rendered page pass `projectId` and `proxyPath` as strings. The publishable key is browser-safe, so a keyed handle travels as the `publishable-key` attribute and the first request carries it. An unset or empty `resumeAttemptId`, `postSignInUrl` and `postSignOutUrl` write no attribute, and an empty `proxyPath` is written as `/`. `purpose`, `steps`, `first`, `accountName` and `userSchema` are attributes too (`account-name` and `user-schema` in markup), and an unset one writes none. Every UI SDK exports the same session helpers (`useSession` and `sessionStore`); the shared read lives in `@zitadel/sdk-core/session`.

The custom element definitions exist only in the browser: importing the package registers the elements there and does nothing on the server. The widgets call the backend through the same-origin `/__nextgen` proxy (the default `proxyPath`), so credentials stay on the app's own origin. In production your hosting platform must provide that path.

## Edge runtimes

The package loads on Cloudflare Workers and Vercel Edge, which have no DOM. The edge build of `@zitadel/components` defines no elements, so the import is a no-op there. A server render emits each widget by its tag name with the same attributes as on every other runtime, and the elements register only in the browser. Nothing renders into the widget on the server: the login starts after the element upgrades in the browser. {@link useSession} reads nothing on a server and returns the `loading` status.

## Where to go next

- The [README on GitHub](https://github.com/zitadel/nextgen/tree/main/packages/sdk-react#readme) has installation, the prop and event tables and deployment notes.
- Start with {@link ZitadelLogin}, then {@link useSession} for your own UI.
