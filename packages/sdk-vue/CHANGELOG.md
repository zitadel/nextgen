# @zitadel/sdk-vue

## 0.12.0

### Minor Changes

- [#4221](https://github.com/zitadel/nextgen/pull/4221) [`09fd9c2`](https://github.com/zitadel/nextgen/commit/09fd9c29d37bffc9781954ea51c24d0536f93aa7) - Make an explicit `purpose="login"` win over the `flow_purpose` query parameter of the page, as any other `purpose` does; an unset `purpose` still lets the parameter decide.
  
  **Breaking:** an app that sets `purpose="login"` and relied on the `flow_purpose` query parameter to override it now starts a login flow. Leave `purpose` unset on the page that the parameter should decide.

- [#4002](https://github.com/zitadel/nextgen/pull/4002) [`d1e37fa`](https://github.com/zitadel/nextgen/commit/d1e37fa15fe46fa295a186a37475d3d65f4d7e63) - Every API operation inside a project now names that project in its path, such as `GET /api/v1/projects/{project_id}/users/{user_id}`, and the platform's own users, teams, sessions and sign-in live under `/api/v1/platform/…`. A call that names no project no longer falls back to the platform: the `zitadel` CLI and the MCP server ask for a project instead.
  
  **Breaking:** the old paths, and `project_id` in request bodies and query strings, stop answering. Upgrade the server, `@zitadel/api`, the SDKs, `<zitadel-login>` and the `zitadel` CLI together; apps on an older SDK cannot sign in to an upgraded server until they move to this release. A project secret on another project's path is now refused with `403 auth.project_mismatch` instead of `404`. In the CLI, `zitadel project get`, `list` and `update` act as you and no longer take `--env`, `--env-file` or `--project`; use a `zitadel platform …` command to act on the platform.
  
  **Breaking (SDKs):** `useMyProjects` (React, Next.js, Vue, Nuxt, Solid, SolidStart, Svelte, SvelteKit, Qwik, Qwik City, TanStack Start) and `injectMyProjects` (Angular) are removed, and so is `projects()` on the server's `getMe()`. The projects a person can act on are a platform account's, answered at `/platform/users/me/projects`; an app's session belongs to its own project and was refused there. Drop the hook; an app that lists a platform person's projects calls the `@zitadel/api` client's `listMyProjects` with a platform session.

- [#4183](https://github.com/zitadel/nextgen/pull/4183) [`dcd4d0b`](https://github.com/zitadel/nextgen/commit/dcd4d0b2aaf137cde0b6b48d2b6e1bc5e21a0734) - Add one-word write actions to the account hooks of every UI SDK. `useMyProfile()` returns `update(fields)`, `useMySessions()` returns `signOut(id)`, `useMyPasskeys()` returns `rename(id, name)` and `remove(id)`, and `useMyConsents()` and `useMyAccessTokens()` return `remove(id)`. In Angular the hooks are `injectMy*`. An action sends the session cookie and the CSRF token, reads again every hook of its kind when it succeeds, and throws a `ZitadelRuntimeError` with the new codes `E_ZITADEL_ACTION_NO_PROJECT`, `E_ZITADEL_ACTION_INVALID_ARGUMENT`, `E_ZITADEL_ACTION_UNAUTHENTICATED`, and `E_ZITADEL_ACTION_FAILED`. Adding a passkey is not an action yet. The identity links hook has no action, because the API has no operation to unlink an account yet. The meta-framework SDKs re-export the hooks, so they gain the actions too.

- [#4171](https://github.com/zitadel/nextgen/pull/4171) [`2096166`](https://github.com/zitadel/nextgen/commit/2096166335c7897ecdede94d4f6c5c6d51278598) - Add the route guards `signedIn()` and `signedOut()` to `@zitadel/sdk-vue` and `@zitadel/sdk-react`, with the options `loginPath` and `redirectTo` and error codes shared with the Angular guards. In Vue, use them as the `beforeEnter` of a route. In React Router, use them as the `loader` of a route, or as the `clientLoader` in framework mode. `signedIn()` redirects a signed-out visitor to `/login` with the requested page in `?next=` and never redirects when the session cannot be read. `sdk-core` holds the decisions in an internal `guardRoute()` and exports the types `ZitadelSignedInOptions` and `ZitadelSignedOutOptions`. The Angular guards now use the same decision: they refuse a `loginPath` or `redirectTo` that is not a router path, leave an earlier `next` out of the new one, and `signedOut()` opens its own `redirectTo` page with any query instead of redirecting to drop it.

- [#4202](https://github.com/zitadel/nextgen/pull/4202) [`ff6bc2c`](https://github.com/zitadel/nextgen/commit/ff6bc2ca039753480755b50ea19edfd2af0ebd68) - Add `accountName`, `flowPurpose` and `teamId` to `signIn()`, the server `ensureAuthenticated()`, the `signedIn()` route guards and `<zitadel-login>`, to pre-fill the sign-in field, open a screen such as `register`, and scope the sign-in to a team; see [the SDK docs](https://zitadel.com/docs/sdks/react).

- [#4089](https://github.com/zitadel/nextgen/pull/4089) [`6be5a60`](https://github.com/zitadel/nextgen/commit/6be5a60658125ef83effcef507b4ecbaf2c52592) - Every SDK has `signIn()` and `signOut()`. When `signOut()` ends a session, or finds that the session of the user the page shows has already ended, it fires `zitadel-signout` on `document`; the sign-out buttons fire it on their own element. The session hooks, `signOut()` and the widgets share one session per page, so a sign-out through any of them shows in all of them. A widget removed from the page before its sign-out answers does not navigate.
  
  **Breaking:** nothing waits for the listeners of `zitadel-signout` any more, and its detail no longer carries `waitUntil`. If something must finish before the user leaves, do it before you call `signOut()`. With `<zitadel-logout>` or `<zitadel-session>`, leave out `post-sign-out-url` and navigate yourself from the listener once your work is done.
  
  **Breaking:** `@zitadel/sdk-core/session` no longer exports `getSession` and `ZitadelGetSessionOptions`; read the session with `sessionStore()` or `useSession()`.

- [#4087](https://github.com/zitadel/nextgen/pull/4087) [`ff80c61`](https://github.com/zitadel/nextgen/commit/ff80c61b584eac0a67b049c4df0efcfd26ed821e) - Add `ZitadelSignedIn` and `ZitadelSignedOut` to every framework SDK: show content only while a user is signed in, or only while no user is signed in.
  
  **Breaking:** `@zitadel/sdk-qwik` and `@zitadel/sdk-qwik-router` need Qwik 2.0.0-rc.6 or newer. Upgrade `@qwik.dev/core`, and `@qwik.dev/router` if you use it.

- [#4086](https://github.com/zitadel/nextgen/pull/4086) [`1da5c12`](https://github.com/zitadel/nextgen/commit/1da5c12ec90e4a7604a896c5ad10d97d7f93863e) - Adds the `zitadel()` app plugin, which registers the project once with `app.use(zitadel({ projectId }))` in `main.ts`, so components and composables read it without a `project` prop. `configureZitadel` and the `project` prop keep working. See the [Vue SDK docs](https://preview.zitadel.com/docs/sdks/vue).

### Patch Changes

- [#4000](https://github.com/zitadel/nextgen/pull/4000) [`8ee794c`](https://github.com/zitadel/nextgen/commit/8ee794c99de92b816d92d7c62f6cd596557d8d23) - The READMEs of the SPA SDKs, `@zitadel/sdk-sveltekit`, `@zitadel/sdk-solid-start` and `@zitadel/sdk-qwik-router` now say how to serve an app under a base path: put the base in front of `postSignInUrl` and `postSignOutUrl`, and for the three server SDKs also set `proxyPath` to the base plus `/__nextgen` in the server settings and in `configureZitadel`, and prefix `protectedRoutes` and `loginPath`.

- [#4160](https://github.com/zitadel/nextgen/pull/4160) [`d9a2319`](https://github.com/zitadel/nextgen/commit/d9a2319d54c34744703f71ea8e7d23962c07cb6d) - Adds a `default` condition to every `exports` entry that listed only `import`, so `next build --webpack` and other bundlers that do not set the `import` condition resolve the SDKs, for example `@zitadel/sdk-next/components`, instead of failing with "Package path is not exported".

- [#3961](https://github.com/zitadel/nextgen/pull/3961) [`5d495eb`](https://github.com/zitadel/nextgen/commit/5d495eb78feb464cf8f88844bf40b64ac9d86cd7) - The skills' `vite.config` snippet no longer fails with `Invalid URL` when `ZITADEL_URL` is unset, as in CI, a fresh clone or a hosted build: the dev proxy falls back to the local server's address. The `zitadel-project` skill served on the MCP endpoint points at `zitadel-add-login` instead of `zitadel setup`.
- Updated dependencies [[`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da), [`3c17915`](https://github.com/zitadel/nextgen/commit/3c17915fcb73845c589171f7ef87f9655256c56e), [`6ae230f`](https://github.com/zitadel/nextgen/commit/6ae230fb694afe861067e12beb1e7612b414f279), [`f64a04c`](https://github.com/zitadel/nextgen/commit/f64a04c4385eb527d12e45aea786a40708d9a426), [`09fd9c2`](https://github.com/zitadel/nextgen/commit/09fd9c29d37bffc9781954ea51c24d0536f93aa7), [`bbfb554`](https://github.com/zitadel/nextgen/commit/bbfb55455443aa293b61805e17582da89798781d), [`b90f6ad`](https://github.com/zitadel/nextgen/commit/b90f6ad69001f268a4e29ca9982c8a888ce7efcf), [`34c03e8`](https://github.com/zitadel/nextgen/commit/34c03e807fc3b8a639af97ff1be278f4fe291bb6), [`5cf285f`](https://github.com/zitadel/nextgen/commit/5cf285fc4c3c9f741ad0c2254eb6030f621907bc), [`5c0775b`](https://github.com/zitadel/nextgen/commit/5c0775bbeb813323d2f397e6b098eded1c1e0a27), [`e8d1e0b`](https://github.com/zitadel/nextgen/commit/e8d1e0b02758f92b0b5256b0859311484de430f8), [`8338315`](https://github.com/zitadel/nextgen/commit/8338315944fd44ed6ec43e5f88179186485565a4), [`f4979c3`](https://github.com/zitadel/nextgen/commit/f4979c35cfa38082b2359e91c20aa4134904553b), [`d1e37fa`](https://github.com/zitadel/nextgen/commit/d1e37fa15fe46fa295a186a37475d3d65f4d7e63), [`1723424`](https://github.com/zitadel/nextgen/commit/1723424283081ec66a0ddef42e5cf79021f901d4), [`6b8f589`](https://github.com/zitadel/nextgen/commit/6b8f5895f946f5d1a27a8a5e8db47247a8f22b99), [`ec02953`](https://github.com/zitadel/nextgen/commit/ec0295389af2a30dc30f1560a81ad95d58c4130c), [`d9a2319`](https://github.com/zitadel/nextgen/commit/d9a2319d54c34744703f71ea8e7d23962c07cb6d), [`dcd4d0b`](https://github.com/zitadel/nextgen/commit/dcd4d0b2aaf137cde0b6b48d2b6e1bc5e21a0734), [`e6a7f7e`](https://github.com/zitadel/nextgen/commit/e6a7f7e7f34820b2c737579b37b389f4590786ce), [`2096166`](https://github.com/zitadel/nextgen/commit/2096166335c7897ecdede94d4f6c5c6d51278598), [`ff6bc2c`](https://github.com/zitadel/nextgen/commit/ff6bc2ca039753480755b50ea19edfd2af0ebd68), [`6be5a60`](https://github.com/zitadel/nextgen/commit/6be5a60658125ef83effcef507b4ecbaf2c52592), [`ff80c61`](https://github.com/zitadel/nextgen/commit/ff80c61b584eac0a67b049c4df0efcfd26ed821e), [`03b40ae`](https://github.com/zitadel/nextgen/commit/03b40ae22d783d15f26a149eefa471472bbed675), [`b00aa26`](https://github.com/zitadel/nextgen/commit/b00aa26907494ce0a61df3f13f52fc353703ff67), [`2b4cc3a`](https://github.com/zitadel/nextgen/commit/2b4cc3a03b99e6f7a424a0b964d215e53df8bacd)]:
  - @zitadel/components@0.12.0
  - @zitadel/sdk-core@0.12.0

## 0.11.0

### Minor Changes

- [#3717](https://github.com/zitadel/nextgen/pull/3717) [`bcdb702`](https://github.com/zitadel/nextgen/commit/bcdb702cb3a11bf5c9e96ffac06cd2640f29432d) - Every UI SDK exports hooks for the signed-in person's own data: the profile, sessions, passkeys, linked identities, consents, password state, personal access tokens, teams and projects. Each hook reads through a shared nanostores store in `@zitadel/sdk-core`, so the page makes one request per resource and every component that uses it shows the same answer. Every meta-framework SDK re-exports the same hooks from its components entry, and its server entry exports `getMe`, which reads the same data on the server: it resolves to `null` when nobody is signed in, and otherwise to an object with one method per hook, such as `profile()` or `sessions()`, which takes the hook's options and resolves with the hook's data. `@zitadel/sdk-core/me` holds the shared read behind it. Writes are not exposed yet.

- [#3490](https://github.com/zitadel/nextgen/pull/3490) [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3) - Every UI SDK now reads who is signed in the same way: `useSession()` in every UI SDK except `sdk-angular`, which has `injectSession()`. Each returns the session's status, identity, error and `isRefreshing` in its framework's reactive form, with `refresh()`, and shares one server read across the page. The meta-framework SDKs that re-export widgets re-export the same hook and session names. Each SDK also exports `sessionStore()` and the `ZitadelSession*` types.
  
  **Breaking:** `@zitadel/sdk-react` no longer exports the one-shot `getSession()`: read the session with `useSession()` in a component or `sessionStore()` outside one. In `sdk-next`, the server read `auth()` is now `getAuth()`, and the browser `getSession()` of `@zitadel/sdk-next/session` is gone: read the session in the browser with `useSession()` or `sessionStore()` from `@zitadel/sdk-next/components`. Unlike the old `getSession()`, they take no project from `NEXT_PUBLIC_ZITADEL_PROJECT_ID`: without `configureZitadel()` or a `projectId`, they report `error`.

- [#1937](https://github.com/zitadel/nextgen/pull/1937) [`e9a9c16`](https://github.com/zitadel/nextgen/commit/e9a9c16196006cb12ace72a5705243517e4bac68) - `<zitadel-session>` and `<zitadel-logout>` now fire `zitadel-session-error` when loading the session or signing out fails with anything other than the backend's no-session answer. The detail is `{ status?, code?, message, phase }`, with `phase` set to `"load"` or `"signout"`, and the SDKs surface it as an `onSessionError` callback (`onSessionError$` in Qwik), typed as `ZitadelSessionErrorDetail`. A failed load shows its error in the session card; the avatar menu stays hidden.

- [#3490](https://github.com/zitadel/nextgen/pull/3490) [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3) - Every UI SDK adds a user hook for code that only needs who is signed in: `useUser()` in every UI SDK except `sdk-angular`, which has `injectUser()`. It shares the one session read of the page, so a page that uses both the session and user hooks causes one request, and it returns the signed-in user with the same status rules as the session hook. The meta-framework SDKs re-export it, and `sdk-core` exports `userStore()` for the same read. The hooks and the store take no arguments: they read the project that `configureZitadel()` set up in the browser page, the same as the session hook and store.

### Patch Changes

- Updated dependencies [[`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`3b016ea`](https://github.com/zitadel/nextgen/commit/3b016ea55018c4e276546e2e407082f46cf6daf4), [`39f39d3`](https://github.com/zitadel/nextgen/commit/39f39d369d56e457fb29e49713f0a1aec670486f), [`9c59214`](https://github.com/zitadel/nextgen/commit/9c5921445b32de8b310fc4da9c6b720a2962eab5), [`52469a2`](https://github.com/zitadel/nextgen/commit/52469a2bb2fa6c2e86972df6bc321e99c6b52b49), [`37e512b`](https://github.com/zitadel/nextgen/commit/37e512b7fd5756fedd031a6be316663814b2cade), [`98496e9`](https://github.com/zitadel/nextgen/commit/98496e9b0b5f90a10ef0319ccbb3e0dbee728805), [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802), [`f16e40a`](https://github.com/zitadel/nextgen/commit/f16e40a4d00bf435dc70899ff19140015f4871f9), [`bcdb702`](https://github.com/zitadel/nextgen/commit/bcdb702cb3a11bf5c9e96ffac06cd2640f29432d), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3), [`e9a9c16`](https://github.com/zitadel/nextgen/commit/e9a9c16196006cb12ace72a5705243517e4bac68), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3), [`3392a0d`](https://github.com/zitadel/nextgen/commit/3392a0d4ca3c841181cbca867fc2b055e8664791), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3)]:
  - @zitadel/components@0.11.0
  - @zitadel/sdk-core@0.11.0

## 0.10.0

### Minor Changes

- [#3321](https://github.com/zitadel/nextgen/pull/3321) [`ac5e295`](https://github.com/zitadel/nextgen/commit/ac5e2955e230bc45339b3d8293f43ad6832ef1eb) - Every SDK now has a warning-free API reference that documents each export, prop, event and option, and exports the same names for the same things. Each framework SDK also exports the widgets of its UI SDK from a `./components` entry, so an app imports everything for its framework from one package. The Angular components use signal inputs and outputs.
  
  **Breaking:** the names that carried the alpha codename now say Zitadel: `createNextgenHandle`, `createNextgenOnRequest`, `createNextgenRequestMiddleware`, `createNextgenMiddleware` and `nextgenMiddleware` are `createZitadelHandle`, `createZitadelOnRequest`, `createZitadelRequestMiddleware`, `createZitadelMiddleware` and `zitadelMiddleware`; `NextgenSession` is `ZitadelAuthSession`; `NextgenMiddlewareOptions` is `ZitadelMiddlewareOptions`; `NextgenProvider` is `ZitadelProvider`; `NextgenHandle` is `ZitadelHandle`; in TanStack Start `NextgenRequestOptions`, `NextgenRequestDecision` and `handleNextgenRequest` are `ZitadelRequestOptions`, `ZitadelRequestResult` and `handleZitadelRequest`; the `nextgenAuth` key on `event.locals`, `event.context` and the Qwik shared map is `zitadelAuth`; the internal header is `x-zitadel-auth-token`; the Qwik Router route file is `plugin@zitadel.ts`; and the Nuxt module key and variables are `zitadel` and `NUXT_ZITADEL_*`, `useState("nextgen-auth")` is `useState("zitadel-auth")`, and `runtimeConfig.public.nextgenProxyPath`, `nextgenApiBase` and `NUXT_PUBLIC_NEXTGEN_*` are `zitadelProxyPath`, `zitadelApiBase` and `NUXT_PUBLIC_ZITADEL_*`. A Nuxt app that keeps any old Nuxt name now fails to build or to start instead of losing its `protectedRoutes`. The legacy `__nextgen_session` cookie is no longer handled; the server already refuses that name. The `/__nextgen` proxy path is unchanged. Also: `@zitadel/sdk-tanstack-start/react` is `@zitadel/sdk-tanstack-start/components`; the Angular classes lose their `Component` suffix and need Angular 19 or newer (`zitadel setup` now refuses Angular 17 and 18); their inputs are read-only signals (`input()`), so code that assigned an input directly (`component.project = value`) must bind it in a template or call `setInput`, and code that read it as a plain value reads `component.project()`; `ZitadelLoginProps` and its siblings are one type per widget, and in Angular they are the inputs only; the flow types come from `@zitadel/sdk-core` (`ZitadelFlowPurpose`, `ZitadelFlowStep`, `ZitadelFlowBehavior`) instead of the generated client; every UI SDK no longer re-exports `ZitadelLoginConfig`, `ZitadelLogoutConfig`, `ZitadelSessionConfig`, the `*Handlers` types, `ZitadelNavigationDetail` or the wrapper attribute types (`ZitadelWidgetAttributes`, `WithZitadelWidgetAttributes`, `Zitadel*ReactProps` and `Zitadel*SvelteProps`); the config, handler and navigation types are in `@zitadel/sdk-core/types`; the `./components` entry of `@zitadel/sdk-tanstack-start` no longer re-exports the session, event and widget-name types; and the helper types `ZitadelWidgetName`, `ZitadelWidgetTag`, `ZitadelStandardAttributeName`, `ZitadelStandardAttributes`, `ZitadelStandardAttributeProps` and the `Zitadel*EventMap` interfaces are no longer exported. The `getSession` option type of `@zitadel/sdk-next` is the `@zitadel/sdk-core` type, which is not a breaking change. Angular's `configureZitadel` is now the shared one, which registers the project once and returns the first handle if it is called again with different values. Every exported type of every SDK now carries the `Zitadel` prefix, so it no longer collides with the types of an app or of an auth library. The most visible renames are `AuthResult` to `ZitadelAuthResult`, `AuthState` to `ZitadelAuthState`, `UnauthState` to `ZitadelUnauthState`, `ClientAuthResult` to `ZitadelClientAuthResult`, `ClientSession` to `ZitadelClientSession`, `AuthOptions` to `ZitadelAuthOptions`, `ProxyHandler` to `ZitadelProxyHandler` and `SessionStore` to `ZitadelSessionStore`.
  
  **Breaking in `@zitadel/components`:** a login flow navigates only to an `http` or `https` URL, so a custom-scheme `redirect_uri` such as `myapp://callback` now fails instead of navigating; `ZitadelFlowStep` is now `name`, `purpose`, `notice` and `error`, so code that reads `step.redirect_url` or `step.fields` fails to compile; `ZitadelRuntimeInput` is `ZitadelRuntimeOptions`; and the sanitiser removes every `on*` attribute, also from `zl-*` elements.
  
  **Behavior:** the login redirect of `@zitadel/sdk-qwik-router` is an absolute URL like the other server SDKs, a proxied redirect keeps a path that starts with several slashes on the origin of the app, and the proxy sends the project secret only on a handoff exchange that the browser marks `Sec-Fetch-Site: same-origin`, or, from an older browser that sends no such header, with an `Origin` that names the host of the app, so a page on another site can no longer sign a visitor in as someone else through the proxy. The Nuxt settings `protectedRoutes`, `ignoredRoutes`, `allowedAlgorithms`, `allowedTokenTypes` and `audience` also accept a comma-separated string. Also: an empty `url` or `projectSecret` now counts as unset in every server SDK and falls back to the next source, `projectSecret` is an option of every server SDK except the Nuxt module, and `protectedRoutes` also matches the percent-decoded path, so `/%61dmin` is protected like `/admin`.
  
  **Breaking in `@zitadel/sdk-core`:** `requiresProjectSecret` takes the request headers as a third argument, `validateOpaqueSessionToken` is removed, `checkOpaqueSessionToken`, `serverSessionCookieName` and `sessionCookieName` take one options object, and `getSession` (also the one of `@zitadel/sdk-next`) throws a `ZitadelRuntimeError` with a `code` instead of a plain `Error`.
  
  **Upgrading:** rename these in your app, or scaffold it again; `zitadel upgrade` does not rename them for you. `@zitadel/api` moves from the dependencies of the SDKs to their development dependencies, and no value export changed.

- [#3448](https://github.com/zitadel/nextgen/pull/3448) [`2205192`](https://github.com/zitadel/nextgen/commit/220519230e4d93d04e9c4162390c02e5fff6b6ae) - The Angular and Vue widgets now wait for an `async` event handler before they navigate, as the React, Solid, Svelte and Qwik widgets already do: each component calls your callback itself and registers what it returns on the event detail's `waitUntil`, so a handler that stores a session finishes before the page leaves. Calling `waitUntil` by hand is still needed only for work a handler starts after it returns.
  
  **Breaking:** `@zitadel/sdk-angular`'s widget events are callback inputs, named as every other SDK names them, and no longer Angular outputs, because an output drops whatever its subscribers return. Replace `(flowStep)`, `(flowInput)`, `(flowComplete)`, `(flowRedirect)` and `(flowError)` on `zitadel-auth-login` with `[onFlowStep]`, `[onFlowInput]`, `[onFlowComplete]`, `[onFlowRedirect]` and `[onFlowError]`, and `(signout)` on `zitadel-auth-logout` and `zitadel-auth-session` with `[onSignout]`: bind the function itself rather than a call, as in `[onFlowComplete]="onComplete"`, and it receives the event detail as its one argument. `ZitadelLoginProps`, `ZitadelLogoutProps` and `ZitadelSessionProps` now carry those callbacks too. `@zitadel/sdk-vue` keeps its template syntax, `@signout="onSignout"` and `@flow-complete="onComplete"`, which Vue hands the component as the matching `onSignout` and `onFlowComplete` prop; a handler's returned promise is no longer discarded, so a handler that returned one by accident now delays the widget's navigation by up to two seconds.

### Patch Changes

- Updated dependencies [[`e96a106`](https://github.com/zitadel/nextgen/commit/e96a1064af04ce779f288a806ede9aca19937c3b), [`3f9bf79`](https://github.com/zitadel/nextgen/commit/3f9bf79fc600b5c935e1e6a55c804983293b9a73), [`36e026f`](https://github.com/zitadel/nextgen/commit/36e026f56078a129e12d4e7cef8963d8d8e55dd8), [`44f8d9b`](https://github.com/zitadel/nextgen/commit/44f8d9b3a0583517eab198ddd8075e7f9ad12c61), [`64490c2`](https://github.com/zitadel/nextgen/commit/64490c22d081dd8ff25fd723cb1cfc5fb3b5a110), [`462cc41`](https://github.com/zitadel/nextgen/commit/462cc412b8369062597233d8a473389a2490f818), [`7c526cd`](https://github.com/zitadel/nextgen/commit/7c526cd0f9ba3d69c2b10d0d67530e9fb2f93ceb), [`7c699e1`](https://github.com/zitadel/nextgen/commit/7c699e18cef5a6806a2aea0b690573bcace19d89), [`ac5e295`](https://github.com/zitadel/nextgen/commit/ac5e2955e230bc45339b3d8293f43ad6832ef1eb), [`2205192`](https://github.com/zitadel/nextgen/commit/220519230e4d93d04e9c4162390c02e5fff6b6ae), [`17e7bf4`](https://github.com/zitadel/nextgen/commit/17e7bf4da6b821b66a3845db90f2e9863ac917ad)]:
  - @zitadel/components@0.10.0
  - @zitadel/sdk-core@0.10.0

## 0.9.0

### Patch Changes

- Updated dependencies []:
  - @zitadel/api@0.9.0
  - @zitadel/components@0.9.0
  - @zitadel/sdk-core@0.9.0

## 0.8.0

### Patch Changes

- Updated dependencies [[`727e952`](https://github.com/zitadel/nextgen/commit/727e952a78b789189552b2cb77a683711790737c), [`51050fc`](https://github.com/zitadel/nextgen/commit/51050fc1b8d164c0a532db5ced883c887780326d), [`44bd34c`](https://github.com/zitadel/nextgen/commit/44bd34c0a460b658974566bc771af0ae15d041a1), [`caf1506`](https://github.com/zitadel/nextgen/commit/caf1506f461ffa52996f3811e4aeb3bf25778afe)]:
  - @zitadel/api@0.8.0
  - @zitadel/sdk-core@0.8.0
  - @zitadel/components@0.8.0

## 0.7.0

### Minor Changes

- [#3054](https://github.com/zitadel/nextgen/pull/3054) [`95e3594`](https://github.com/zitadel/nextgen/commit/95e359410545820646d25649a79faeaa2ea2f86f) - The SDK READMEs and the `zitadel` CLI's agent skill now point at `@zitadel/testing`, the test kit that runs your app's end-to-end tests against a real local Zitadel server. A new guide shows how to sign seeded users in, start tests signed in and test passkeys: https://preview.zitadel.com/docs/guides/test-your-app

### Patch Changes

- Updated dependencies [[`eedebf1`](https://github.com/zitadel/nextgen/commit/eedebf10695859770992487f65bdd73a1acb8ac4), [`92df356`](https://github.com/zitadel/nextgen/commit/92df35690cce6e742689556a1b9cce8f02bf9259), [`abe0207`](https://github.com/zitadel/nextgen/commit/abe02078fe2d7679a0bf76f7121ee74059e076fb), [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0), [`050f361`](https://github.com/zitadel/nextgen/commit/050f361d28a0e6f900bc00e47a461b0938cd54e1), [`0860713`](https://github.com/zitadel/nextgen/commit/086071351ac81424f2b53e810d1173dd8389cd9e), [`3d6fba7`](https://github.com/zitadel/nextgen/commit/3d6fba7485989700f730319527f494899df6ab1a), [`f666929`](https://github.com/zitadel/nextgen/commit/f66692920e7d324dd74c33b7272de86b6424e4b7), [`6ec4c8b`](https://github.com/zitadel/nextgen/commit/6ec4c8b55bdc3a1a1f599eefa38fbb9708d0e3bd), [`adf0112`](https://github.com/zitadel/nextgen/commit/adf0112b58fab5c5fb6eba233680a74f9a566d32), [`15afc63`](https://github.com/zitadel/nextgen/commit/15afc6395b3f0f07a0578a2235c32c371fdfd5ab), [`b66b18f`](https://github.com/zitadel/nextgen/commit/b66b18f08de82f858fa5e3a8d4f703e4476e51e4), [`06d55b4`](https://github.com/zitadel/nextgen/commit/06d55b49e70b3193da5cc2bb668134772707488e), [`d74c989`](https://github.com/zitadel/nextgen/commit/d74c989193ff87eca616365a0d5c66d1f5c3466c), [`7d1dfa6`](https://github.com/zitadel/nextgen/commit/7d1dfa61b17b31c576eeb114eadd9bcb1662e696), [`8bac5fd`](https://github.com/zitadel/nextgen/commit/8bac5fde36160591dbff98e8d79be4d030484469), [`8ff8273`](https://github.com/zitadel/nextgen/commit/8ff8273110523e15480118027b97b68ae3bbe3f6), [`6b7fd1e`](https://github.com/zitadel/nextgen/commit/6b7fd1e437a28654bfd92207ba3bd731852e8bce)]:
  - @zitadel/api@0.7.0
  - @zitadel/components@0.7.0
  - @zitadel/sdk-core@0.7.0

## 0.6.0

### Patch Changes

- Updated dependencies [[`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e), [`bcd9413`](https://github.com/zitadel/nextgen/commit/bcd9413e7f1065cde76afb4149fddadd3e843cb6), [`c52126e`](https://github.com/zitadel/nextgen/commit/c52126ed0bad6656dc97d582628479075a476bb1), [`b665fe5`](https://github.com/zitadel/nextgen/commit/b665fe5229180cbc604b6e57085b73236160df94), [`81df24d`](https://github.com/zitadel/nextgen/commit/81df24d34accdf7a135d2930103a7812899b3401), [`71a0eea`](https://github.com/zitadel/nextgen/commit/71a0eeaaa47a72a6ef3f35e78cb3fcf2a688124b), [`d4e7203`](https://github.com/zitadel/nextgen/commit/d4e720361e3428eb0454aafff9c0d37e89ad2824)]:
  - @zitadel/api@0.6.0
  - @zitadel/components@0.6.0
  - @zitadel/sdk-core@0.6.0

## 0.5.0

### Patch Changes

- Updated dependencies [[`1332c85`](https://github.com/zitadel/nextgen/commit/1332c85f4211617f19e1d49e02fa5f7c02e7223c), [`7f2568d`](https://github.com/zitadel/nextgen/commit/7f2568d166800273f7aaa42a3e5a2c6fcb5d5cf0), [`1746222`](https://github.com/zitadel/nextgen/commit/174622246ec30e7291ef86610599b865976fe87b), [`f818392`](https://github.com/zitadel/nextgen/commit/f81839289a21eb653f4dbabd361d97ad769efdf6), [`cbab822`](https://github.com/zitadel/nextgen/commit/cbab822b77f9c9dc5d53cf985a983df95cabfa99), [`69df981`](https://github.com/zitadel/nextgen/commit/69df981d45891196b2146156d80d598b1b350560), [`3b7660e`](https://github.com/zitadel/nextgen/commit/3b7660e807ad5c97604b39ac8df3f0425705901a), [`1420ccb`](https://github.com/zitadel/nextgen/commit/1420ccb257b7acae0d055c81c3886f1e8155a268), [`f76173b`](https://github.com/zitadel/nextgen/commit/f76173bf6a4de80a8eb0c49692df1e21c1497e61), [`48d8872`](https://github.com/zitadel/nextgen/commit/48d88726409a2e414c5b9d9999d2c5701493788a), [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db), [`e7799e9`](https://github.com/zitadel/nextgen/commit/e7799e933cd71dfea188724944d3f8369d952121), [`8f490a4`](https://github.com/zitadel/nextgen/commit/8f490a426b96120cb0aafd38b9995bb47332eede), [`503e27b`](https://github.com/zitadel/nextgen/commit/503e27b9017ac0bbf93e785f94b36c32ba361bfd)]:
  - @zitadel/api@0.5.0
  - @zitadel/components@0.5.0
  - @zitadel/sdk-core@0.5.0

## 0.4.0

### Patch Changes

- Updated dependencies [[`0a00b60`](https://github.com/zitadel/nextgen/commit/0a00b60ad40068b39ecb1a4eb9b988f7276d2924), [`79d8dd0`](https://github.com/zitadel/nextgen/commit/79d8dd01660b5bb7a2d936aa330c3d591a8d3954), [`eb363f0`](https://github.com/zitadel/nextgen/commit/eb363f04586c594ae893253a6089b21e6e2e390a), [`26097dd`](https://github.com/zitadel/nextgen/commit/26097dd104c9b6fd6b9e8183921464b54f851a10), [`1ca73bd`](https://github.com/zitadel/nextgen/commit/1ca73bdeb158ad7b9f947e9c0b795cab33d93195), [`eaa07c3`](https://github.com/zitadel/nextgen/commit/eaa07c36f3c76a963214faa8a230f3befa2cff9b), [`665ea7d`](https://github.com/zitadel/nextgen/commit/665ea7db04c57c3abe2b9d60030fcd68f6339e15), [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da)]:
  - @zitadel/api@0.4.0
  - @zitadel/sdk-core@0.4.0
  - @zitadel/components@0.4.0

## 0.3.0

### Patch Changes

- Updated dependencies [[`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3), [`bc22739`](https://github.com/zitadel/nextgen/commit/bc22739b93d9575f7a278098569df5cecbdf8f15), [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3)]:
  - @zitadel/api@0.3.0
  - @zitadel/components@0.3.0
  - @zitadel/sdk-core@0.3.0

## 0.2.0

### Patch Changes

- [#2317](https://github.com/zitadel/nextgen/pull/2317) [`5092d59`](https://github.com/zitadel/nextgen/commit/5092d59756c22718e3bd2c1d376a46ae48d958c8) - The React, Vue, Solid, Svelte, Qwik and Angular SDKs' published types now resolve under strict Node ESM resolution (`node16` and `nodenext`), and `@zitadel/components` exports `defaultTemplate` and `layoutChromeCss` as plain strings, so its declarations import no chunk without types.

- [#2328](https://github.com/zitadel/nextgen/pull/2328) [`31ef6c1`](https://github.com/zitadel/nextgen/commit/31ef6c1ec87540b0ac5f7b54e6087c67aded32e1) - The packages no longer ship `.d.ts.map` files. They pointed at `src` files the packages do not publish, so an editor's go-to-definition already landed on the `.d.ts`; it still does.
- Updated dependencies [[`2d78353`](https://github.com/zitadel/nextgen/commit/2d78353e4191d576d8d163d312ae78be0e6c4341), [`53386a7`](https://github.com/zitadel/nextgen/commit/53386a7de897e2e0605495246231d42558b27e87), [`fedce7e`](https://github.com/zitadel/nextgen/commit/fedce7e399b15ebe9e1068e072f864f89ffb7bc8), [`db036a5`](https://github.com/zitadel/nextgen/commit/db036a50ad5ae80f7d7d5159ceaeecca4fb5992d), [`dcc1282`](https://github.com/zitadel/nextgen/commit/dcc1282fc30ae06735cdeb627eb013e3ec35df4f), [`c0e9b41`](https://github.com/zitadel/nextgen/commit/c0e9b417cc1814294ef337b1f9e0713553a54bd5), [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19), [`727b716`](https://github.com/zitadel/nextgen/commit/727b71610839dfd9cc214c73689940f6d29681d6), [`4bcb7c3`](https://github.com/zitadel/nextgen/commit/4bcb7c3a56d988929099e5c5431f705841963f92), [`2ecde76`](https://github.com/zitadel/nextgen/commit/2ecde76e573c125fd86b7cf7b918619426b624bd), [`89a3471`](https://github.com/zitadel/nextgen/commit/89a34712236d2edc2deb6f482b56a636726956e3), [`33918fa`](https://github.com/zitadel/nextgen/commit/33918faa4ac9300e53d43bf99b55191ba2daa07f), [`5ea7fe4`](https://github.com/zitadel/nextgen/commit/5ea7fe4f9bcaa323c67d2cd347e53e9ba9048d02), [`c21caeb`](https://github.com/zitadel/nextgen/commit/c21caeb5e6c797d092a970129eb2238884d9c9f3), [`704911f`](https://github.com/zitadel/nextgen/commit/704911f26bd82497536579ff07f334da361ecc83), [`5092d59`](https://github.com/zitadel/nextgen/commit/5092d59756c22718e3bd2c1d376a46ae48d958c8), [`31ef6c1`](https://github.com/zitadel/nextgen/commit/31ef6c1ec87540b0ac5f7b54e6087c67aded32e1)]:
  - @zitadel/api@0.2.0
  - @zitadel/components@0.2.0
  - @zitadel/sdk-core@0.2.0

## 0.1.0

### Patch Changes

- [#2178](https://github.com/zitadel/nextgen/pull/2178) [`3b206b2`](https://github.com/zitadel/nextgen/commit/3b206b2453cabf4da6840396f2be0e96b4ede8fa) Thanks [@mridang](https://github.com/mridang)! - The widgets now wait for their listeners before they navigate. The detail of `zitadel-flow-redirect`, `zitadel-flow-complete` and `zitadel-signout` carries a `waitUntil(promise)` function; the widget navigates once every promise a listener passed has settled, or after two seconds, and at once when none was passed. The React, Solid, Svelte and Qwik wrappers forward each callback's returned promise to `waitUntil`, so an async or lazily loaded handler runs before the page unloads; the Vue and Angular wrappers expose `waitUntil` on the event detail for a handler to call itself.
- Updated dependencies [[`114c32c`](https://github.com/zitadel/nextgen/commit/114c32c4a86f7b05794528b889faad159d59bf3f), [`5680eb7`](https://github.com/zitadel/nextgen/commit/5680eb76a273b722456d567f94554e828bcf55e9), [`17523dc`](https://github.com/zitadel/nextgen/commit/17523dcf8e55d9d8a07f27a05c6597749f81ef9b), [`8ef9c49`](https://github.com/zitadel/nextgen/commit/8ef9c495c97188893fd8b879c524ce8e097fa52b), [`dedd93b`](https://github.com/zitadel/nextgen/commit/dedd93ba07e58108771019e70466e858b504c374), [`1653960`](https://github.com/zitadel/nextgen/commit/16539605bbdeadbcf4d8ac2bbfa7e3e16b1af557), [`e3cd8f8`](https://github.com/zitadel/nextgen/commit/e3cd8f81111f3298b5635e31ab3c63a2ce293707), [`be96308`](https://github.com/zitadel/nextgen/commit/be96308eec43f3ffe04a62fd414a18ea2b1ccb21), [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1), [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1), [`831cb81`](https://github.com/zitadel/nextgen/commit/831cb81978e65f1b5d41b41330c31e9c43fd2030), [`3b206b2`](https://github.com/zitadel/nextgen/commit/3b206b2453cabf4da6840396f2be0e96b4ede8fa)]:
  - @zitadel/api@0.1.0
  - @zitadel/components@0.1.0
  - @zitadel/sdk-core@0.1.0

## 1.0.0-alpha.28

### Minor Changes

- [#2075](https://github.com/zitadel/nextgen/pull/2075) [`f64c9c4`](https://github.com/zitadel/nextgen/commit/f64c9c46b0475e143abd68c2c16e67f134773f08) Thanks [@mridang](https://github.com/mridang)! - The ZitadelLogin, ZitadelLogout and ZitadelSession wrappers of the React, Vue, Svelte, Solid and Qwik SDKs now pass the standard HTML attributes (class, style, id, title, slot, hidden, role, tabindex, data-* and aria-*) to the widget element, so an app can position, style and label a widget without an extra wrapper element, and their props types accept exactly those attributes besides the widget's own props. All five use one definition, standardAttributes in @zitadel/sdk-core/types, which also exports the widgetTags constant that names the three widget elements. This changes behaviour for React and Vue callers: those wrappers used to pass every extra prop or attribute on to the element, and now pass only the standard attributes, so a prop such as an event handler, srcdoc or part no longer reaches the element. In Svelte, removing the title prop leaves title="null" on the element. In Angular the component tag already carries the standard attributes, so that SDK is unchanged. The TanStack Start entry re-exports the new React types.

### Patch Changes

- [#2099](https://github.com/zitadel/nextgen/pull/2099) [`20e5433`](https://github.com/zitadel/nextgen/commit/20e5433792cb70a515ad3e22730d8b1ae6dbee74) Thanks [@mridang](https://github.com/mridang)! - The Vue entry now imports `@zitadel/components` itself to register the widget elements in the browser, like every other client entry, and loads on edge runtimes, where the components package has no elements and the import does nothing.

- Updated dependencies [[`0f4b901`](https://github.com/zitadel/nextgen/commit/0f4b901f60f2ed20bff71e321564d3b1fc187eab), [`4efca9c`](https://github.com/zitadel/nextgen/commit/4efca9c361ecf7d7806d6147ca3e2e6a31241e23), [`20e5433`](https://github.com/zitadel/nextgen/commit/20e5433792cb70a515ad3e22730d8b1ae6dbee74), [`437c7f1`](https://github.com/zitadel/nextgen/commit/437c7f127395ac45c8b014948c627516c1f9b4af), [`fce5b01`](https://github.com/zitadel/nextgen/commit/fce5b01506a1941f743c25a51a4011955c7b9bd8), [`fa301b9`](https://github.com/zitadel/nextgen/commit/fa301b96daf57512cef6ffb4eb60fdd49cff33e4), [`628e101`](https://github.com/zitadel/nextgen/commit/628e101e5c254ab8bdaca830fc6e4acbd084b41e), [`12b3226`](https://github.com/zitadel/nextgen/commit/12b3226ca941e51534d834c23eea01a872153d9f), [`5bf2573`](https://github.com/zitadel/nextgen/commit/5bf257321b290dc54befe3a32b4c39027bd25a2b), [`f65cebe`](https://github.com/zitadel/nextgen/commit/f65cebe8142daaab33882a8ae22822a75bd94e6f), [`e90dade`](https://github.com/zitadel/nextgen/commit/e90dade940d52ce4827ed63d0171d0de68cf2959), [`f64c9c4`](https://github.com/zitadel/nextgen/commit/f64c9c46b0475e143abd68c2c16e67f134773f08)]:
  - @zitadel/api@1.0.0-alpha.28
  - @zitadel/components@1.0.0-alpha.28
  - @zitadel/sdk-core@1.0.0-alpha.28

## 1.0.0-alpha.27

### Minor Changes

- [#2055](https://github.com/zitadel/nextgen/pull/2055) [`bdf4347`](https://github.com/zitadel/nextgen/commit/bdf4347950868e3c35d3e6109d48f16dbe17781d) Thanks [@fforootd](https://github.com/fforootd)! - Signing in after a protected route sent you to the login page now takes you back to that route. The middleware of `@zitadel/sdk-next`, `@zitadel/sdk-nuxt` and the other server SDKs sends a signed-out visit to `/login?next=<path>`, and `<zitadel-login>` now returns to that path after sign-in instead of always going to its `post-sign-in-url`, which pages generated by `zitadel setup` set to `/profile`. Only a path on the login page's own origin is followed: a `next` that is a full URL, starts with `//`, or contains a backslash or a control character is ignored, and the widget goes to `post-sign-in-url` as before. Pages that use `next` for something of their own can keep the old behavior with `force-post-sign-in-url` on the element, or `forcePostSignInUrl` on every SDK's `ZitadelLogin`.

### Patch Changes

- Updated dependencies [[`eec415d`](https://github.com/zitadel/nextgen/commit/eec415d551befd25e3e057b36274fed31743db20), [`bdf4347`](https://github.com/zitadel/nextgen/commit/bdf4347950868e3c35d3e6109d48f16dbe17781d), [`bdf4347`](https://github.com/zitadel/nextgen/commit/bdf4347950868e3c35d3e6109d48f16dbe17781d)]:
  - @zitadel/sdk-core@1.0.0-alpha.27
  - @zitadel/components@1.0.0-alpha.27
  - @zitadel/api@1.0.0-alpha.27

## 1.0.0-alpha.26

### Minor Changes

- [#1630](https://github.com/zitadel/nextgen/pull/1630) [`3949dab`](https://github.com/zitadel/nextgen/commit/3949daba71747aa6590ef6d454df482329f3322b) Thanks [@peintnermax](https://github.com/peintnermax)! - feat: password fields in `<zitadel-login>` now have a show/hide button, as
  NIST SP 800-63B recommends. It is on by default; set `suppress-password-toggle`
  on the element (a `suppressPasswordToggle` prop on every framework wrapper) to
  hide it. The setting belongs to the embedding page and is not stored with the
  branding.

  The button replaces the clear button on password fields, so the field shows
  one icon. It sits in the tab order right after the input, so keyboard users
  can reach it, while a pointer click keeps focus in the field. A revealed
  field opts out of spellcheck and autocorrect, and it is hidden again on
  submit, form reset and step change. The widget applies the setting to its
  fields directly, so it also holds for ejected templates; it is not a
  `<zl-field>` attribute.

  `@zitadel/testing`: the flow helpers' label fallback (`flowField` with a
  `label`, used by `loginWithPassword` and `registerWithPassword`) now matches
  the field by its textbox role, so the toggle's "Show password" name never
  competes with the password field.

- [#1938](https://github.com/zitadel/nextgen/pull/1938) [`9564ecf`](https://github.com/zitadel/nextgen/commit/9564ecf403a6e3383c7bf2215708e897aed1f124) Thanks [@mridang](https://github.com/mridang)! - Every SDK's `ZitadelLogin` now takes `resumeFlowId`, documented in its README, so a page can resume an existing sign-in flow (for example one kept across a reload) without reaching for the element. Clearing it, or passing `null` or an empty string, on `<zitadel-login>` now means "no handle" in every framework, which falls back to the `flow` query parameter as before.

### Patch Changes

- [#1977](https://github.com/zitadel/nextgen/pull/1977) [`2f2b873`](https://github.com/zitadel/nextgen/commit/2f2b87360d8604bf0f82271fb27958fbd29170f3) Thanks [@mridang](https://github.com/mridang)! - The SPA SDK READMEs now have an Installation section with the `@alpha` dist-tag and name their peer dependencies, and the Agent Skills use one install-note wording and the same `npx @zitadel/cli@alpha setup` command for scaffolding a new app.

- [#1965](https://github.com/zitadel/nextgen/pull/1965) [`40470cc`](https://github.com/zitadel/nextgen/commit/40470ccc49759e091c72e103430df0e035dc1f9e) Thanks [@mridang](https://github.com/mridang)! - The READMEs and agent skills now explain what to do when an app server-renders the widgets: mount them on the client only, after hydration, or, where the SDK wrapper writes the project id and proxy path as attributes (React, Solid, Svelte), pass them as strings instead of a `project` object; the Vue, Angular and Qwik wrappers set them as element properties, so those pages point to client-only mounting or a raw `<zitadel-login>` element.

- [#1995](https://github.com/zitadel/nextgen/pull/1995) [`decabad`](https://github.com/zitadel/nextgen/commit/decabad10dcd9fb78e5745a62d1e0a9434bd76c0) Thanks [@mridang](https://github.com/mridang)! - The READMEs and agent skills of every SDK now list the same widget props (including `heading`, `logoutLabel` and `suppressPasswordToggle`) and all six widget events, and the Next.js and Nuxt SDKs list the events their widgets dispatch.

- [#1956](https://github.com/zitadel/nextgen/pull/1956) [`bdfca75`](https://github.com/zitadel/nextgen/commit/bdfca75531cd27245da2056b0d048723be012820) Thanks [@mridang](https://github.com/mridang)! - The README and Agent Skill install commands now name the `@alpha` dist-tag (`pnpm add @zitadel/sdk-react@alpha`). Without it, npm installs an old preview from `latest` instead of the current release.

- [#2024](https://github.com/zitadel/nextgen/pull/2024) [`c0c48ce`](https://github.com/zitadel/nextgen/commit/c0c48ce3102fc25d2719eb6d3fa46507757a9e5d) Thanks [@mridang](https://github.com/mridang)! - Every SDK README now has a Requirements section after Installation that lists the peer dependencies the package declares and links the TypeScript floor shared by all SDKs, instead of the Next.js, Nuxt, Qwik City, SolidStart, SvelteKit and TanStack Start READMEs having none and the others restating the reason for the floor.

- [#1948](https://github.com/zitadel/nextgen/pull/1948) [`eef798c`](https://github.com/zitadel/nextgen/commit/eef798c54db423216548f076f71249c505086166) Thanks [@mridang](https://github.com/mridang)! - The Vue components now bind the string props that have a widget default (`heading`, `logoutLabel`, `variant`, `theme` and `lang`) as attributes in the browser (and as plain attributes on the server, where Vue before 3.5.27 would otherwise write the `^` prefix into the markup), so an unset prop leaves the web component's own default in place instead of the empty string Vue assigns to a property. For example, `<ZitadelSession />` without a `heading` shows the default "Signed in as" title rather than an empty one, and a prop that is cleared after being set restores that default.

  The Vue peer dependency is now `>=3.2`: the attribute binding needs Vue 3.2, and the components already relied on `expose`, which also arrived in 3.2.

- [#1970](https://github.com/zitadel/nextgen/pull/1970) [`e704b1c`](https://github.com/zitadel/nextgen/commit/e704b1c9a8af834c68fbbc6dcba919992879f343) Thanks [@mridang](https://github.com/mridang)! - Fix the Vue `ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` components writing their configuration into server-rendered pages under names the widget never reads. The server markup now carries `project-id`, `proxy-path` and `url` attributes, including the values from a `project` handle, so the widget is configured when the browser upgrades it, before Vue hydrates.

- Updated dependencies [[`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7), [`17f56de`](https://github.com/zitadel/nextgen/commit/17f56de60ea40128898b6142d93a22c6fc6f2acd), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`66ad8b6`](https://github.com/zitadel/nextgen/commit/66ad8b6a3b2bc42ea8e4678940b686a15a1555ea), [`40470cc`](https://github.com/zitadel/nextgen/commit/40470ccc49759e091c72e103430df0e035dc1f9e), [`b4886f9`](https://github.com/zitadel/nextgen/commit/b4886f98de362ef6e80cb5e49a38e97daa2288b0), [`290dfe6`](https://github.com/zitadel/nextgen/commit/290dfe6f1c9b45d592e42703573a6acd5b16fa2a), [`4a4132f`](https://github.com/zitadel/nextgen/commit/4a4132fd2dc13f3a833a7aa0ab1dd35ef9b8fd6b), [`a76143e`](https://github.com/zitadel/nextgen/commit/a76143ef82829d098a30de40542f1c9bffb8eb99), [`cba30e6`](https://github.com/zitadel/nextgen/commit/cba30e6df9d61cf399c9d3f7288d21e97c63dd88), [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7), [`3949dab`](https://github.com/zitadel/nextgen/commit/3949daba71747aa6590ef6d454df482329f3322b), [`7fbd942`](https://github.com/zitadel/nextgen/commit/7fbd942580560ccab74d3fdd19b3e1eb6d922ee7), [`bdfca75`](https://github.com/zitadel/nextgen/commit/bdfca75531cd27245da2056b0d048723be012820), [`4a5578b`](https://github.com/zitadel/nextgen/commit/4a5578bf825132c047f37d124d616a3a4f9e9da9), [`44abdb8`](https://github.com/zitadel/nextgen/commit/44abdb8e827ce34d7aae8d620d43904b3142baf9), [`40c35c8`](https://github.com/zitadel/nextgen/commit/40c35c8f49e4e967ff701cf510b6cc6a4e776fc8), [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7), [`02c751f`](https://github.com/zitadel/nextgen/commit/02c751fc59b542e1c9ac6081875a91aa03bc0cbc), [`9564ecf`](https://github.com/zitadel/nextgen/commit/9564ecf403a6e3383c7bf2215708e897aed1f124), [`36fbcb4`](https://github.com/zitadel/nextgen/commit/36fbcb4e5383a0d6764efc44e9ac6da4e5c8d596), [`b3b0b28`](https://github.com/zitadel/nextgen/commit/b3b0b2888f0e64a4805f373a9835d8dc853add84), [`c205f49`](https://github.com/zitadel/nextgen/commit/c205f49fa0c6c0ea44407da6776cdb6e5dcfdfc9), [`13042d8`](https://github.com/zitadel/nextgen/commit/13042d8957738091ac428f28c7191f9b2e912697), [`c095aa3`](https://github.com/zitadel/nextgen/commit/c095aa334f77b5b59b6f72baae22703cd7c5369d), [`8182584`](https://github.com/zitadel/nextgen/commit/8182584001fe2115851022e8f92e696db52ee8be), [`3301e90`](https://github.com/zitadel/nextgen/commit/3301e90778a633b6d900a8ca427944f9e0b996d8)]:
  - @zitadel/sdk-core@1.0.0-alpha.26
  - @zitadel/api@1.0.0-alpha.26
  - @zitadel/components@1.0.0-alpha.26

## 1.0.0-alpha.25

### Minor Changes

- [#1287](https://github.com/zitadel/nextgen/pull/1287) [`0ca8019`](https://github.com/zitadel/nextgen/commit/0ca80197fedb2755964617d9fe5f17e08b1cb95b) Thanks [@mridang](https://github.com/mridang)! - Render the identity providers a login step offers. A new `<zl-sso-providers>` atom draws one button per entry in the step's `sso_providers`, choosing one submits the reserved `sso` action with that connection's id, and the orchestrator follows the `redirect_url` the engine answers with — a new `zitadel-flow-redirect` event, kept separate from `zitadel-flow-complete` because nobody is signed in yet and the flow resumes when the provider returns. Every SDK forwards it, as `onFlowRedirect` in React, Solid and Svelte, `flowRedirect` in Vue and Angular, and `onFlowRedirect$` in Qwik. The atom is driven entirely by the step's data: a mark is looked up by the connection's `template` (Google ships one), and a template without one still gets a working button rather than a wrong logo, which is what a tenant's own OIDC connection will always look like. Copy for the provider buttons and for the `register-sso` and `sso-conflict` steps is added to every builtin locale, and `applySsoProviders()` in the mock API package lets a test or playground offer providers the way a project that ran `zitadel sso enable` does. The shipped `centered` and `minimal` designs carry the provider block; the retired split and hero designs ([#1039](https://github.com/zitadel/nextgen/issues/1039)) do not, so a tenant still on a revision published from one of those sees no provider buttons until it moves to `centered` or `minimal`.

- [#1406](https://github.com/zitadel/nextgen/pull/1406) [`46a366f`](https://github.com/zitadel/nextgen/commit/46a366fabf688964b3a62158e6922902f0f0045b) Thanks [@mridang](https://github.com/mridang)! - Add a per-framework Agent Skill for each SDK and `@zitadel/components`, alongside a top-level `zitadel` router skill that routes to the right one. The skills are distributed through the repo (not published to npm); a single `npx skills add zitadel/nextgen --full-depth` installs the whole set, giving a coding agent framework-specific guidance for integrating Zitadel auth into a React, Next.js, Angular, Nuxt, Vue, Solid, Svelte, or Qwik app — including existing apps the CLI can't scaffold — and for embedding the `<zitadel-login>` web component directly. Each skill is discover-first: it teaches the integration pattern and points at the installed package's own README and types for exact APIs, so it does not drift with the package version.

### Patch Changes

- Updated dependencies [[`3937a77`](https://github.com/zitadel/nextgen/commit/3937a7724380c0e59ff039e946053945a8e6475d), [`0ca8019`](https://github.com/zitadel/nextgen/commit/0ca80197fedb2755964617d9fe5f17e08b1cb95b), [`d821e91`](https://github.com/zitadel/nextgen/commit/d821e91a4f778b29a524c8a67129951795a16f8d), [`4af9f8e`](https://github.com/zitadel/nextgen/commit/4af9f8ec460b3f83f11bece0d4134f0fa1d2e52e), [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d), [`6aca9bb`](https://github.com/zitadel/nextgen/commit/6aca9bb9afcb6e2b33f9e5e5cf5af6c1319d4fe1), [`6821cc6`](https://github.com/zitadel/nextgen/commit/6821cc62356ef75cce936907d203470f35cd1a9a), [`c03400d`](https://github.com/zitadel/nextgen/commit/c03400d0a6263534a1fe862eacf198d62979230d), [`77369ca`](https://github.com/zitadel/nextgen/commit/77369ca215600478d8f56740406ce9f52cf09d00), [`7897a77`](https://github.com/zitadel/nextgen/commit/7897a77cd7963591827bf1427574f0bb0b2df827), [`46a366f`](https://github.com/zitadel/nextgen/commit/46a366fabf688964b3a62158e6922902f0f0045b), [`faccf02`](https://github.com/zitadel/nextgen/commit/faccf02136ff713718e103b18d4128e5a665d02e), [`0ca8019`](https://github.com/zitadel/nextgen/commit/0ca80197fedb2755964617d9fe5f17e08b1cb95b), [`790ce8e`](https://github.com/zitadel/nextgen/commit/790ce8eb90ba043574f5822216e88de89b5767c9), [`59c6e9a`](https://github.com/zitadel/nextgen/commit/59c6e9ab1f6a77c327be53bd7ffe89073f2192f2), [`b208b0c`](https://github.com/zitadel/nextgen/commit/b208b0c7635b7c146c0fa7294ead08c92eba6cd2), [`9b7b4b2`](https://github.com/zitadel/nextgen/commit/9b7b4b2268b968b03752393850c28d047eca13cc), [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010), [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010), [`9b7b4b2`](https://github.com/zitadel/nextgen/commit/9b7b4b2268b968b03752393850c28d047eca13cc)]:
  - @zitadel/api@1.0.0-alpha.25
  - @zitadel/components@1.0.0-alpha.25
  - @zitadel/sdk-core@1.0.0-alpha.25

## 1.0.0-alpha.24

### Patch Changes

- Updated dependencies [[`91b1eb6`](https://github.com/zitadel/nextgen/commit/91b1eb653fc00633cf64e9d93c9edf73e3687933), [`4bea70a`](https://github.com/zitadel/nextgen/commit/4bea70a7244b44e62476e6dd2dc6b8e4a7bd1a45), [`e61c854`](https://github.com/zitadel/nextgen/commit/e61c8545f06ce9ebe25e7f2e0d344cb6f8efb0d0), [`f2e81dd`](https://github.com/zitadel/nextgen/commit/f2e81dd84af7e47c06c084365dea983ee59a305b), [`8853408`](https://github.com/zitadel/nextgen/commit/88534088991a21027f7e7dd6bea1ff76fe43edf0), [`d7615bc`](https://github.com/zitadel/nextgen/commit/d7615bcd1253b7163333f84c9b51f5923eb684b7)]:
  - @zitadel/api@1.0.0-alpha.24
  - @zitadel/components@1.0.0-alpha.24
  - @zitadel/sdk-core@1.0.0-alpha.24

## 1.0.0-alpha.23

### Patch Changes

- Updated dependencies [[`3a10eb6`](https://github.com/zitadel/nextgen/commit/3a10eb61dd7e597ccd5b62d8a39453fb7645673e), [`f8c5a24`](https://github.com/zitadel/nextgen/commit/f8c5a24aa87015e722f2f6ecfb276b839d46f4de), [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71), [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71), [`fc1bb82`](https://github.com/zitadel/nextgen/commit/fc1bb8299cd1dddde0b5490d74385576b83e4ad4), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9), [`85db700`](https://github.com/zitadel/nextgen/commit/85db70036625cdf6dc4560487c4f7cf6f6694a1d), [`583a8ed`](https://github.com/zitadel/nextgen/commit/583a8ed0c6142539539eb6e082de8dbfe11a3246), [`6c3f4a3`](https://github.com/zitadel/nextgen/commit/6c3f4a35e6466e9335ebb00b9943902faef8f2f8), [`205cef5`](https://github.com/zitadel/nextgen/commit/205cef525ee26250b652ee40f0b35622dc05caea), [`85fb5ab`](https://github.com/zitadel/nextgen/commit/85fb5abc1edd8699b86898e57d31c4938a6228a5), [`58c25fd`](https://github.com/zitadel/nextgen/commit/58c25fd9dd9776ab3d92a86515c879d6f4888de4), [`8fc4472`](https://github.com/zitadel/nextgen/commit/8fc44720d0b93f6d5450bff85cb8ed984712156a), [`b70e520`](https://github.com/zitadel/nextgen/commit/b70e52035b433e7c3293c54be43352bb59e78dc2), [`ce3c67c`](https://github.com/zitadel/nextgen/commit/ce3c67c10b7ef7f20a30335fedb07325b6146cad)]:
  - @zitadel/api@1.0.0-alpha.23
  - @zitadel/components@1.0.0-alpha.23
  - @zitadel/sdk-core@1.0.0-alpha.23

## 1.0.0-alpha.22

### Patch Changes

- Updated dependencies [[`82186ce`](https://github.com/zitadel/nextgen/commit/82186ce7da8dd96cd0f178a3a7c9994d7ee00cea), [`af21963`](https://github.com/zitadel/nextgen/commit/af21963a99d6f827699249fa524fbc64f2e6baab)]:
  - @zitadel/api@1.0.0-alpha.22
  - @zitadel/components@1.0.0-alpha.22
  - @zitadel/sdk-core@1.0.0-alpha.22

## 1.0.0-alpha.21

### Patch Changes

- Updated dependencies [[`a59b288`](https://github.com/zitadel/nextgen/commit/a59b288e4e52a3274c1ab4b5e4c241f1083aac6b), [`7a06425`](https://github.com/zitadel/nextgen/commit/7a06425a1b30a448bf05da8d870bd4570d304060)]:
  - @zitadel/api@1.0.0-alpha.21
  - @zitadel/components@1.0.0-alpha.21
  - @zitadel/sdk-core@1.0.0-alpha.21

## 1.0.0-alpha.20

### Patch Changes

- Updated dependencies [[`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b), [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b), [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b)]:
  - @zitadel/components@1.0.0-alpha.20
  - @zitadel/api@1.0.0-alpha.20
  - @zitadel/sdk-core@1.0.0-alpha.20

## 0.1.0-alpha.19

### Minor Changes

- [#830](https://github.com/zitadel/nextgen/pull/830) [`35d25c3`](https://github.com/zitadel/nextgen/commit/35d25c3add44611197363ff088fc940ee3858c78) Thanks [@fforootd](https://github.com/fforootd)! - Theming and header controls for the login surface:
  - The primary button now consumes the semantic `--zl-primary` /
    `--zl-primary-foreground` pair (Figma-owned values; the previous legacy
    role tokens remain as fallback). Expect a slight visual shift on stock
    buttons; setting the pair on the host element — or
    `branding.palette.primary` / `branding.palette.on_primary`, which now
    feed both vocabularies — restyles the CTA. Hover intentionally stays on
    the legacy hover role until Figma publishes a primary-scoped hover value.
  - `branding.palette.link` finally reaches the links: card navigation,
    forgot-password, and field links consume a new `--zl-color-text-link`
    contract variable (defined by default as an alias of the existing purple
    accent, which resolves per theme). Previously the palette key recolored
    pills instead of links.
  - New `suppress-header` boolean on `<zitadel-login>` and
    `<zitadel-session>` (and a `suppressHeader` prop on every framework
    wrapper): visually hides the widget's own heading block while keeping it
    in the accessibility tree — for embeds whose page already carries the
    heading. Works with user-ejected branding templates too.

### Patch Changes

- [#856](https://github.com/zitadel/nextgen/pull/856) [`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344) Thanks [@fforootd](https://github.com/fforootd)! - The package documentation now matches what the packages actually do. The Next and Nuxt guides drop the removed `api-base` attribute in favor of `configureZitadel()` and the `project` property; the Nuxt guide documents the Nuxt module (what `zitadel setup` wires) with its real options and the `useAuth()` / `useZitadelProject()` composables, alongside the hand-rolled middleware path with its full option set. `@zitadel/sdk-core` and `@zitadel/api` gain real documentation of their entry points, `@zitadel/config` gains a package README, and the SPA guides document the `ZitadelSession` card and point local no-proxy experiments at the local runtime's actual default port (8080). The flow-editing guide copied into `.zitadel/flows/` no longer suggests cross-flow `switch`/`pivot` transitions, which the runtime does not execute yet, and API examples use the real prefixed ID format (`proj_…`, `team_…`) instead of a retired naming scheme.

- Updated dependencies [[`d1e967d`](https://github.com/zitadel/nextgen/commit/d1e967d74ee339f9695f73185dd3097b19f527a2), [`c2888bd`](https://github.com/zitadel/nextgen/commit/c2888bdfd3c2a21fefd76a9b7fa80507d97cd88b), [`61a0eee`](https://github.com/zitadel/nextgen/commit/61a0eee0abb310a834d94b72a74f351035021be8), [`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344), [`fc3d154`](https://github.com/zitadel/nextgen/commit/fc3d154f2fabb722c6f94633fd6c10bc60d0a657), [`35d25c3`](https://github.com/zitadel/nextgen/commit/35d25c3add44611197363ff088fc940ee3858c78), [`e26f376`](https://github.com/zitadel/nextgen/commit/e26f37617f5d3a3f92f00c07aad89a98ee9d754f), [`b7235f7`](https://github.com/zitadel/nextgen/commit/b7235f7a0ede460e504376974b370d3d95e0d3c6), [`f1049fd`](https://github.com/zitadel/nextgen/commit/f1049fd1b07086ffd070ecdd0b2d80958efd72f2), [`37e9cb9`](https://github.com/zitadel/nextgen/commit/37e9cb903943d34eebadfb44457872892f296823), [`11e6ab5`](https://github.com/zitadel/nextgen/commit/11e6ab57d611f4dc0f9732b958bff1302d4ea689), [`11e6ab5`](https://github.com/zitadel/nextgen/commit/11e6ab57d611f4dc0f9732b958bff1302d4ea689)]:
  - @zitadel/components@0.1.0-alpha.19
  - @zitadel/api@0.1.0-alpha.19
  - @zitadel/sdk-core@0.1.0-alpha.19

## 0.1.0-alpha.18

### Minor Changes

- [#711](https://github.com/zitadel/nextgen/pull/711) [`5208d86`](https://github.com/zitadel/nextgen/commit/5208d863015f78c9618317398ceda1e959c13296) Thanks [@fforootd](https://github.com/fforootd)! - The framework SDK packages (react, vue, angular, svelte, solid, qwik, nuxt) now re-export the `businessLocales` copy overlay from `@zitadel/components`, so an app that only declares its framework SDK as a direct dependency can wire the work-email wording without reaching into `@zitadel/components` (which strict package managers would not resolve). `zitadel setup --use-case business` uses this to wire the overlay into every framework's generated auth pages — previously only Next scaffolds got the business copy; the SPA scaffolds pass a plain `locales` prop to the wrapper components, and `doctor --fix` regenerates the same markup from the recorded use case.

- [#686](https://github.com/zitadel/nextgen/pull/686) [`e375e18`](https://github.com/zitadel/nextgen/commit/e375e1811b9d03ceae8b517cf2230f52957e8a5c) Thanks [@fforootd](https://github.com/fforootd)! - The framework SDK wrappers now expose the widgets' surface contract: `ZitadelLogin` and `ZitadelSession` accept `variant` (`widget` | `page`) and `theme` (`light` | `dark` | `auto`), and `ZitadelLogout` accepts `theme`, across the React, Vue, Angular, Svelte, Qwik, and Solid wrappers. The `locales` prop additionally accepts partial dictionaries, so presets like `businessLocales` are directly assignable. Apps scaffolded by `zitadel setup` pin `variant="page"` on the generated `/profile` page's `<zitadel-session>` (keeping it full-page under the new widget-first default) and reference the SDK-shipped React JSX declarations instead of carrying a hand-maintained copy.

### Patch Changes

- [#561](https://github.com/zitadel/nextgen/pull/561) [`d9607d1`](https://github.com/zitadel/nextgen/commit/d9607d19949c516f241de058aea69994b084f90b) Thanks [@fforootd](https://github.com/fforootd)! - docs: replace `@zitadel/edge-proxy` production guidance in the package READMEs with the ADR 036 model — platform rewrites/minimal worker plus a publishable key, no secrets on the platform (scaffolding tracked in zitadel/nextgen#560)

- Updated dependencies [[`7120ce3`](https://github.com/zitadel/nextgen/commit/7120ce328eb9c63bbc6ff0bad0465c7f1f49e602), [`ff66683`](https://github.com/zitadel/nextgen/commit/ff66683eeb0daa3a12e7d11fed01076ac8c2ba58), [`e375e18`](https://github.com/zitadel/nextgen/commit/e375e1811b9d03ceae8b517cf2230f52957e8a5c), [`7ea32f8`](https://github.com/zitadel/nextgen/commit/7ea32f82b582e37944535b537940f035bdda8cde), [`2c63b47`](https://github.com/zitadel/nextgen/commit/2c63b47c025e1255683b0b8cd2c48a3e25f79b3a), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c), [`1f66979`](https://github.com/zitadel/nextgen/commit/1f6697956ee81a5a28812905283ddb94f649250f), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c), [`310014f`](https://github.com/zitadel/nextgen/commit/310014f1ec8df441b161d12bb01658d27aa1f478), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c), [`d2bca36`](https://github.com/zitadel/nextgen/commit/d2bca36bdaa09168363e8e581cc4f0ef5db7eeb8), [`e0b8d3d`](https://github.com/zitadel/nextgen/commit/e0b8d3d66356f80d658198edccca3d6d77077c29), [`97470b2`](https://github.com/zitadel/nextgen/commit/97470b2d51fdf815463336ffe7999f864e510f13), [`ca91e8f`](https://github.com/zitadel/nextgen/commit/ca91e8f0368a59f9b96df2f380ec708b3b678f6c), [`ca91e8f`](https://github.com/zitadel/nextgen/commit/ca91e8f0368a59f9b96df2f380ec708b3b678f6c), [`e58a4c1`](https://github.com/zitadel/nextgen/commit/e58a4c1161d11d519d04cb944ab2875270ddc8c2), [`e375e18`](https://github.com/zitadel/nextgen/commit/e375e1811b9d03ceae8b517cf2230f52957e8a5c), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c), [`4b984af`](https://github.com/zitadel/nextgen/commit/4b984afbbde622b6f86d90ff327f4b21f9526785), [`40c8537`](https://github.com/zitadel/nextgen/commit/40c8537efc12203fce05855b9536500a4a78621a), [`e375e18`](https://github.com/zitadel/nextgen/commit/e375e1811b9d03ceae8b517cf2230f52957e8a5c), [`6394228`](https://github.com/zitadel/nextgen/commit/6394228f61426eed4bd28d0df781a98b42a9ac95), [`1395911`](https://github.com/zitadel/nextgen/commit/1395911519a40ceb4e06e8b68729376553d2768d), [`cb42772`](https://github.com/zitadel/nextgen/commit/cb427725b28a650739c5c86e72187f3df1529570), [`e375e18`](https://github.com/zitadel/nextgen/commit/e375e1811b9d03ceae8b517cf2230f52957e8a5c), [`f2cec14`](https://github.com/zitadel/nextgen/commit/f2cec1417437c4f7d33dc4bd2281b802cfebe406), [`41a2de2`](https://github.com/zitadel/nextgen/commit/41a2de240cb446cd12b438a442a55e7b90287e80), [`2975c4d`](https://github.com/zitadel/nextgen/commit/2975c4dabec68ac1a8569d6a34960de50dced1b8), [`fc441fe`](https://github.com/zitadel/nextgen/commit/fc441fed87b8f15c1b17ccdda07272d61803c862), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c), [`65da8b1`](https://github.com/zitadel/nextgen/commit/65da8b18b8a1af4e484d7cf494f8142f0539fb41)]:
  - @zitadel/api@0.1.0-alpha.18
  - @zitadel/components@0.1.0-alpha.18
  - @zitadel/sdk-core@0.1.0-alpha.18

## 0.1.0-alpha.17

### Patch Changes

- Updated dependencies [[`79d4179`](https://github.com/zitadel/nextgen/commit/79d417924518c9ea272136db1f46aaf237497999), [`363482e`](https://github.com/zitadel/nextgen/commit/363482e27c88ac96c9a2b48c880e5caa5a4dcf65), [`a0b39a1`](https://github.com/zitadel/nextgen/commit/a0b39a119408a6fa02e8e1e45ebd5dd14b96c01b)]:
  - @zitadel/components@0.1.0-alpha.17
  - @zitadel/api@0.1.0-alpha.17
  - @zitadel/sdk-core@0.1.0-alpha.17

## 0.1.0-alpha.16

### Patch Changes

- [#514](https://github.com/zitadel/nextgen/pull/514) [`1eec59e`](https://github.com/zitadel/nextgen/commit/1eec59ee924cc2b12df11f5541d6a2eef8caa6c2) Thanks [@fforootd](https://github.com/fforootd)! - Select a flow definition by name. `<zitadel-login>` gains a `flow-name`
  attribute (`flowName` prop on every framework wrapper) that sends
  `flow_definition_name` on flow start, so a project with several synced
  flows can run a specific one instead of the audience-resolved default.
  An unknown name or a purpose mismatch surfaces as a clear startup error
  naming the attribute. Audience selection itself is now honored and
  deterministic: hinted app beats hinted team beats the newest unscoped
  flow, and a flow scoped to an app/team no longer captures the project
  default. The flows README and plan/apply docs explain how to add and
  select a second flow.

  Because newest-unscoped-wins means a new flow can silently take over the
  default login, `plan` warns on any create of an active, unscoped flow in
  a project that already has flows (`warn/default-flow-swap`, a
  non-blocking `# warning:` line and a `--json` warnings entry) — scope
  the flow via `audience` or pin `flow-name` in the widget to opt out.
  The offline dialect gains the committed `auth-methods`/`auth-method`
  meta-schema copies that `user-schema.json` references, so editors
  resolve the full dialect without network access.

- [#502](https://github.com/zitadel/nextgen/pull/502) [`bdf2906`](https://github.com/zitadel/nextgen/commit/bdf29064ab783f1d14ea554f3512bf243e86d3b5) Thanks [@fforootd](https://github.com/fforootd)! - Scaffolded projects now explain their own next step. `zitadel setup` writes
  an `AGENTS.md` guidance section for AI agents and an "Authentication
  (Zitadel)" section into the app README (marker-fenced — existing content is
  never clobbered), copies the flow/schema dialect meta-schemas into
  `.zitadel/meta/`, and scaffolds flow files with
  `"$schema": "../meta/flow-definition.json"` so editors validate and
  autocomplete flow edits offline. The `$schema` pointer is local-only: sync
  ignores it and write-back preserves it. `ZitadelLogin` wrappers gain typed
  `locales`/`lang` props for labelling custom flow steps (see the new
  "Customize copy" docs page).

  `zitadel eject` removes what setup wrote: the marker-fenced guidance section
  is stripped from `README.md`/`AGENTS.md` (content outside the markers is
  untouched), and a file is deleted only when nothing but the scaffold-created
  header would remain — no stale golden path survives pointing at deleted
  `.zitadel/` files.

  Every SDK wrapper now forwards `locales`/`lang` to the widget (previously
  only React did; Solid/Qwik/Svelte accepted and discarded them, Vue/Angular
  did not expose them). The flow dialect meta-schema (`@zitadel/server`
  embeds it; `@zitadel/config` ships the committed copy) marks a transition's
  `action` as nullable, matching the OpenAPI contract — editors no longer
  flag `"action": null`.

- Updated dependencies [[`e4d55d2`](https://github.com/zitadel/nextgen/commit/e4d55d22c64d28a19597718417af6447a66a5852), [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19), [`1eec59e`](https://github.com/zitadel/nextgen/commit/1eec59ee924cc2b12df11f5541d6a2eef8caa6c2), [`754c7f6`](https://github.com/zitadel/nextgen/commit/754c7f6d8b970438a5ffa2c5c57ef72a2b5ed657), [`e9593cd`](https://github.com/zitadel/nextgen/commit/e9593cd4f74f5ebc010150a2ed8a3ae03b7d5d87), [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19), [`bdf2906`](https://github.com/zitadel/nextgen/commit/bdf29064ab783f1d14ea554f3512bf243e86d3b5), [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19), [`69b6b6a`](https://github.com/zitadel/nextgen/commit/69b6b6a0fa934cbbd81deba46192b3b1346612a8)]:
  - @zitadel/components@0.1.0-alpha.16
  - @zitadel/sdk-core@0.1.0-alpha.16
  - @zitadel/api@0.1.0-alpha.16

## 0.1.0-alpha.15

### Patch Changes

- Updated dependencies [[`f45d47c`](https://github.com/zitadel/nextgen/commit/f45d47c5850edc83a55b5ad7364a59ffac4fd37c)]:
  - @zitadel/components@0.1.0-alpha.15
  - @zitadel/api@0.1.0-alpha.15
  - @zitadel/sdk-core@0.1.0-alpha.15

## 0.1.0-alpha.14

### Minor Changes

- [#443](https://github.com/zitadel/nextgen/pull/443) [`ea193dc`](https://github.com/zitadel/nextgen/commit/ea193dc0fabdf3c49fa9c3e3bae4cf242001d630) Thanks [@bastionstack](https://github.com/bastionstack)! - Add a post-sign-in `<zitadel-session>` "signed in as" card: a dedicated element exposed through every SPA SDK and re-exported from sdk-next. CLI scaffolds now render it as the post-sign-in `/profile` page (with a Logout action) across all frameworks. Identity is read from `GET /sessions/me`, preferring `name` then `email` then `user_id`.

  `<zitadel-logout>` now sources its identity from the same `getMySession` operation instead of the `__nextgen_display` cookie, so both signed-in surfaces work against the real backend. Both components route their `getMySession`/`revokeMySession` calls through the shared `api-client` wrappers that enforce `credentials: "include"`.

### Patch Changes

- Updated dependencies [[`54dcc87`](https://github.com/zitadel/nextgen/commit/54dcc87084dd2d2b8314d08221354683bae64c6b), [`605abe1`](https://github.com/zitadel/nextgen/commit/605abe1f04a011c05bd4be2179556052eae6c007), [`ea193dc`](https://github.com/zitadel/nextgen/commit/ea193dc0fabdf3c49fa9c3e3bae4cf242001d630)]:
  - @zitadel/components@0.1.0-alpha.14
  - @zitadel/api@0.1.0-alpha.14
  - @zitadel/sdk-core@0.1.0-alpha.14

## 0.1.0-alpha.13

### Patch Changes

- Updated dependencies [[`b574f3a`](https://github.com/zitadel/nextgen/commit/b574f3a6e6122439fadd6f971b73a61b8554f293)]:
  - @zitadel/api@0.1.0-alpha.13
  - @zitadel/components@0.1.0-alpha.13
  - @zitadel/sdk-core@0.1.0-alpha.13

## 0.1.0-alpha.12

### Patch Changes

- Updated dependencies [[`2c32a90`](https://github.com/zitadel/nextgen/commit/2c32a90b41bdc7da736a2c3be0e8e851dbe59333), [`237c3c7`](https://github.com/zitadel/nextgen/commit/237c3c73a319e74c1411e3b04a1bb1a0e9d91051), [`a2f6526`](https://github.com/zitadel/nextgen/commit/a2f65266e00ee461e8e7fb1dee35e5add30b7199)]:
  - @zitadel/components@0.1.0-alpha.12
  - @zitadel/api@0.1.0-alpha.12
  - @zitadel/sdk-core@0.1.0-alpha.12

## 0.1.0-alpha.11

### Minor Changes

- [#285](https://github.com/zitadel/nextgen/pull/285) [`76e7381`](https://github.com/zitadel/nextgen/commit/76e7381f796ca04a7d34f349c456ee172dc714b6) Thanks [@mridang](https://github.com/mridang)! - Add Solid, Svelte and Qwik SPA SDKs that wrap the zitadel-login and zitadel-logout web components, mirroring sdk-react and sdk-vue. Every framework SDK now forwards the widget's five events (zitadel-flow-step, zitadel-flow-input, zitadel-flow-complete, zitadel-flow-error and zitadel-signout) as idiomatic callbacks, emits, or outputs that carry the typed event detail, with the shared detail types exported from @zitadel/sdk-core. All six framework SDKs build with Vite.

### Patch Changes

- Updated dependencies [[`76e7381`](https://github.com/zitadel/nextgen/commit/76e7381f796ca04a7d34f349c456ee172dc714b6), [`0b81768`](https://github.com/zitadel/nextgen/commit/0b8176857395d25c95343b5b320d074e0ba2c102), [`050f5d7`](https://github.com/zitadel/nextgen/commit/050f5d7a39a2a9160346276203e8da82db137478)]:
  - @zitadel/sdk-core@0.1.0-alpha.11
  - @zitadel/components@0.1.0-alpha.11
  - @zitadel/api@0.1.0-alpha.11

## 0.1.0-alpha.10

### Patch Changes

- Updated dependencies [[`acb5b54`](https://github.com/zitadel/nextgen/commit/acb5b549386efcc5ede005871b145c1cd0f9ac5e)]:
  - @zitadel/components@0.1.0-alpha.10
  - @zitadel/api@0.1.0-alpha.10
  - @zitadel/sdk-core@0.1.0-alpha.10

## 0.1.0-alpha.9

### Patch Changes

- Updated dependencies []:
  - @zitadel/api@0.1.0-alpha.9
  - @zitadel/components@0.1.0-alpha.9
  - @zitadel/sdk-core@0.1.0-alpha.9

## 0.1.0-alpha.8

### Patch Changes

- Updated dependencies []:
  - @zitadel/api@0.1.0-alpha.8
  - @zitadel/components@0.1.0-alpha.8
  - @zitadel/sdk-core@0.1.0-alpha.8

## 0.1.0-alpha.7

### Patch Changes

- Updated dependencies []:
  - @zitadel/api@0.1.0-alpha.7
  - @zitadel/components@0.1.0-alpha.7
  - @zitadel/sdk-core@0.1.0-alpha.7

## 0.1.0-alpha.6

### Patch Changes

- Updated dependencies [[`30b4b41`](https://github.com/zitadel/nextgen/commit/30b4b411a9c99fc61d991f739636f93d7bee5b1d)]:
  - @zitadel/components@0.1.0-alpha.6
  - @zitadel/api@0.1.0-alpha.6
  - @zitadel/sdk-core@0.1.0-alpha.6

## 0.1.0-alpha.5

### Patch Changes

- Updated dependencies [[`f77ca44`](https://github.com/zitadel/nextgen/commit/f77ca44e85565976d26de0b6444b7fc5b1616e8c), [`3795b67`](https://github.com/zitadel/nextgen/commit/3795b6793c72b92300fc6a7d21c7562f0a25343e)]:
  - @zitadel/components@0.1.0-alpha.5
  - @zitadel/api@0.1.0-alpha.5
  - @zitadel/sdk-core@0.1.0-alpha.5

## 0.1.0-alpha.4

### Patch Changes

- Updated dependencies [[`ce237ef`](https://github.com/zitadel/nextgen/commit/ce237ef355422c666769eef20df78bdc8ec0e0f9)]:
  - @zitadel/components@0.1.0-alpha.4
  - @zitadel/api@0.1.0-alpha.4
  - @zitadel/sdk-core@0.1.0-alpha.4

## 0.1.0-alpha.3

### Patch Changes

- Updated dependencies []:
  - @zitadel/api@0.1.0-alpha.3
  - @zitadel/components@0.1.0-alpha.3
  - @zitadel/sdk-core@0.1.0-alpha.3

## 0.1.0-alpha.2

### Patch Changes

- Updated dependencies [[`b0094f4`](https://github.com/zitadel/nextgen/commit/b0094f4255854c571664e746f70447c365c52af2), [`ce89c59`](https://github.com/zitadel/nextgen/commit/ce89c5941b4ae90849fac720ecc4a2a0c49c245d), [`01aed1e`](https://github.com/zitadel/nextgen/commit/01aed1e0de4ffd1ec6d78f8fa73f0ce19b907aa0), [`09aa2b1`](https://github.com/zitadel/nextgen/commit/09aa2b13da9dd0e15453f46f4d62fb2863835a0c), [`c097a5f`](https://github.com/zitadel/nextgen/commit/c097a5f0b720e58920c692ec909960e9c44696e3)]:
  - @zitadel/api@0.1.0-alpha.2
  - @zitadel/components@0.1.0-alpha.2
  - @zitadel/sdk-core@0.1.0-alpha.2

## 0.1.0-alpha.0

### Minor Changes

- [#230](https://github.com/zitadel/nextgen/pull/230) [`52afa4f`](https://github.com/zitadel/nextgen/commit/52afa4fad509a7b3ff48ad262b6b0d9f975c5fe4) Thanks [@mridang](https://github.com/mridang)! - Add React, Vue and Angular SPA SDKs that wrap the zitadel-login / zitadel-logout web components, mirroring sdk-next and sdk-nuxt.
