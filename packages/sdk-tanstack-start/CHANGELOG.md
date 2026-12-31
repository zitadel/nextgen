# @zitadel/sdk-tanstack-start

## 0.12.0

### Minor Changes

- [#4002](https://github.com/zitadel/nextgen/pull/4002) [`d1e37fa`](https://github.com/zitadel/nextgen/commit/d1e37fa15fe46fa295a186a37475d3d65f4d7e63) - Every API operation inside a project now names that project in its path, such as `GET /api/v1/projects/{project_id}/users/{user_id}`, and the platform's own users, teams, sessions and sign-in live under `/api/v1/platform/…`. A call that names no project no longer falls back to the platform: the `zitadel` CLI and the MCP server ask for a project instead.
  
  **Breaking:** the old paths, and `project_id` in request bodies and query strings, stop answering. Upgrade the server, `@zitadel/api`, the SDKs, `<zitadel-login>` and the `zitadel` CLI together; apps on an older SDK cannot sign in to an upgraded server until they move to this release. A project secret on another project's path is now refused with `403 auth.project_mismatch` instead of `404`. In the CLI, `zitadel project get`, `list` and `update` act as you and no longer take `--env`, `--env-file` or `--project`; use a `zitadel platform …` command to act on the platform.
  
  **Breaking (SDKs):** `useMyProjects` (React, Next.js, Vue, Nuxt, Solid, SolidStart, Svelte, SvelteKit, Qwik, Qwik City, TanStack Start) and `injectMyProjects` (Angular) are removed, and so is `projects()` on the server's `getMe()`. The projects a person can act on are a platform account's, answered at `/platform/users/me/projects`; an app's session belongs to its own project and was refused there. Drop the hook; an app that lists a platform person's projects calls the `@zitadel/api` client's `listMyProjects` with a platform session.

- [#4178](https://github.com/zitadel/nextgen/pull/4178) [`ec02953`](https://github.com/zitadel/nextgen/commit/ec0295389af2a30dc30f1560a81ad95d58c4130c) - Add `ensureAuthenticated()` and `ensureUnauthenticated()` to the eight full-stack SDKs. `ensureAuthenticated()` stops a signed-out request inside a page, loader or action by redirecting to `loginPath` (default `/login`) with the page in `?next=`, never redirects when the session cannot be read (it answers `503`, and Next.js throws `E_ZITADEL_ENSURE_SESSION_UNKNOWN` because a page cannot set a status), and returns the signed-in state so `session` needs no null check. `ensureUnauthenticated()` sends a signed-in visitor to `redirectTo` (default `/`) and keeps a request with a pending sign-in open. Astro returns `{ redirect: Response }` because it cannot throw a redirect. `sdk-core` holds the decisions in `decideEnsureAuthenticated()` and `decideEnsureUnauthenticated()`. Both take an optional `pageUrl`, the page the visitor asked for, for a request whose own URL is not the page, such as a server function that a client-side navigation calls; only its path and query are used. `ensureAuthenticated()` also takes `basePath`, the base path of the app, so a sign-in page behind the guard is found. `ensureUnauthenticated()` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP` when the page is its own `redirectTo`, and refuses a `redirectTo` that leaves the origin of the request.

- [#4183](https://github.com/zitadel/nextgen/pull/4183) [`dcd4d0b`](https://github.com/zitadel/nextgen/commit/dcd4d0b2aaf137cde0b6b48d2b6e1bc5e21a0734) - Add one-word write actions to the account hooks of every UI SDK. `useMyProfile()` returns `update(fields)`, `useMySessions()` returns `signOut(id)`, `useMyPasskeys()` returns `rename(id, name)` and `remove(id)`, and `useMyConsents()` and `useMyAccessTokens()` return `remove(id)`. In Angular the hooks are `injectMy*`. An action sends the session cookie and the CSRF token, reads again every hook of its kind when it succeeds, and throws a `ZitadelRuntimeError` with the new codes `E_ZITADEL_ACTION_NO_PROJECT`, `E_ZITADEL_ACTION_INVALID_ARGUMENT`, `E_ZITADEL_ACTION_UNAUTHENTICATED`, and `E_ZITADEL_ACTION_FAILED`. Adding a passkey is not an action yet. The identity links hook has no action, because the API has no operation to unlink an account yet. The meta-framework SDKs re-export the hooks, so they gain the actions too.

- [#4223](https://github.com/zitadel/nextgen/pull/4223) [`e6a7f7e`](https://github.com/zitadel/nextgen/commit/e6a7f7e7f34820b2c737579b37b389f4590786ce) - The server middleware takes a `signInOptions` option with `accountName`, `flowPurpose` and `teamId`, and puts them on the login page of the `protectedRoutes` redirect, the same URL `ensureAuthenticated()` builds. A value that is not acceptable refuses the redirect with `E_ZITADEL_NAVIGATION_REFUSED`.

- [#4202](https://github.com/zitadel/nextgen/pull/4202) [`ff6bc2c`](https://github.com/zitadel/nextgen/commit/ff6bc2ca039753480755b50ea19edfd2af0ebd68) - Add `accountName`, `flowPurpose` and `teamId` to `signIn()`, the server `ensureAuthenticated()`, the `signedIn()` route guards and `<zitadel-login>`, to pre-fill the sign-in field, open a screen such as `register`, and scope the sign-in to a team; see [the SDK docs](https://zitadel.com/docs/sdks/react).

- [#4089](https://github.com/zitadel/nextgen/pull/4089) [`6be5a60`](https://github.com/zitadel/nextgen/commit/6be5a60658125ef83effcef507b4ecbaf2c52592) - Every SDK has `signIn()` and `signOut()`. When `signOut()` ends a session, or finds that the session of the user the page shows has already ended, it fires `zitadel-signout` on `document`; the sign-out buttons fire it on their own element. The session hooks, `signOut()` and the widgets share one session per page, so a sign-out through any of them shows in all of them. A widget removed from the page before its sign-out answers does not navigate.
  
  **Breaking:** nothing waits for the listeners of `zitadel-signout` any more, and its detail no longer carries `waitUntil`. If something must finish before the user leaves, do it before you call `signOut()`. With `<zitadel-logout>` or `<zitadel-session>`, leave out `post-sign-out-url` and navigate yourself from the listener once your work is done.
  
  **Breaking:** `@zitadel/sdk-core/session` no longer exports `getSession` and `ZitadelGetSessionOptions`; read the session with `sessionStore()` or `useSession()`.

- [#4087](https://github.com/zitadel/nextgen/pull/4087) [`ff80c61`](https://github.com/zitadel/nextgen/commit/ff80c61b584eac0a67b049c4df0efcfd26ed821e) - Add `ZitadelSignedIn` and `ZitadelSignedOut` to every framework SDK: show content only while a user is signed in, or only while no user is signed in.
  
  **Breaking:** `@zitadel/sdk-qwik` and `@zitadel/sdk-qwik-router` need Qwik 2.0.0-rc.6 or newer. Upgrade `@qwik.dev/core`, and `@qwik.dev/router` if you use it.

### Patch Changes

- [#4080](https://github.com/zitadel/nextgen/pull/4080) [`f64a04c`](https://github.com/zitadel/nextgen/commit/f64a04c4385eb527d12e45aea786a40708d9a426) - The docs, the READMEs and the `zitadel-cli` skill name every operation by the path the server serves since the project moved into the path: `/projects/{project_id}/…` for a project's operations and `/platform/…` for the platform's own, such as personal access tokens. The quickstart's and the API reference's `curl` examples, the personal access token guide and the SDK proxy page called paths that now answer `404`.
  
  `zitadel api --help` shows a path that exists (`/projects/proj_…/users/user_…/teams`) and says a path names its project. A `404` with `req.not_found` from `@zitadel/api` now says the client and the server are likely different versions, in either direction: an app on an SDK released before this change calls paths the server has moved.

- [#4283](https://github.com/zitadel/nextgen/pull/4283) [`1723424`](https://github.com/zitadel/nextgen/commit/1723424283081ec66a0ddef42e5cf79021f901d4) - `protectedRoutes` covers a page however its path is spelled, so `/Profile` asks for a sign-in like `/profile`. A middleware of your own that calls `matchesRoutes` from `@zitadel/sdk-core` for such routes should call the new `matchesProtectedRoutes`.

- [#4160](https://github.com/zitadel/nextgen/pull/4160) [`d9a2319`](https://github.com/zitadel/nextgen/commit/d9a2319d54c34744703f71ea8e7d23962c07cb6d) - Adds a `default` condition to every `exports` entry that listed only `import`, so `next build --webpack` and other bundlers that do not set the `import` condition resolve the SDKs, for example `@zitadel/sdk-next/components`, instead of failing with "Package path is not exported".

- [#3974](https://github.com/zitadel/nextgen/pull/3974) [`7ab6a51`](https://github.com/zitadel/nextgen/commit/7ab6a516e965a41b53e8c9bda45c82bc9330f3c9) - The Next.js, Nuxt and TanStack Start skills now cover what `setup` used to do. Next.js: `proxy.ts` (or `middleware.ts`) sits beside the `app` directory, and the root layout reads the session inside `<Suspense>` as the README does. Nuxt: `app.vue` renders `<NuxtPage />`, `vue.compilerOptions.isCustomElement` accepts the `zitadel-` tags, and a built server runs with `node --env-file=.env.local`. All three pin the dev port, and TanStack Start says how to merge into an existing `src/start.ts`.

- [#4191](https://github.com/zitadel/nextgen/pull/4191) [`3fd5344`](https://github.com/zitadel/nextgen/commit/3fd534451e9b822477c620242c552d20d6754f0d) - Document that `ensureAuthenticated` answers `503` to a client that calls the server function over HTTP, and that TanStack Router answers `500` when the same server function is awaited in `beforeLoad` or a loader during a server-rendered page load.
- Updated dependencies [[`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da), [`3c17915`](https://github.com/zitadel/nextgen/commit/3c17915fcb73845c589171f7ef87f9655256c56e), [`6ae230f`](https://github.com/zitadel/nextgen/commit/6ae230fb694afe861067e12beb1e7612b414f279), [`f64a04c`](https://github.com/zitadel/nextgen/commit/f64a04c4385eb527d12e45aea786a40708d9a426), [`09fd9c2`](https://github.com/zitadel/nextgen/commit/09fd9c29d37bffc9781954ea51c24d0536f93aa7), [`bbfb554`](https://github.com/zitadel/nextgen/commit/bbfb55455443aa293b61805e17582da89798781d), [`b90f6ad`](https://github.com/zitadel/nextgen/commit/b90f6ad69001f268a4e29ca9982c8a888ce7efcf), [`34c03e8`](https://github.com/zitadel/nextgen/commit/34c03e807fc3b8a639af97ff1be278f4fe291bb6), [`5cf285f`](https://github.com/zitadel/nextgen/commit/5cf285fc4c3c9f741ad0c2254eb6030f621907bc), [`5c0775b`](https://github.com/zitadel/nextgen/commit/5c0775bbeb813323d2f397e6b098eded1c1e0a27), [`e8d1e0b`](https://github.com/zitadel/nextgen/commit/e8d1e0b02758f92b0b5256b0859311484de430f8), [`8338315`](https://github.com/zitadel/nextgen/commit/8338315944fd44ed6ec43e5f88179186485565a4), [`f4979c3`](https://github.com/zitadel/nextgen/commit/f4979c35cfa38082b2359e91c20aa4134904553b), [`d1e37fa`](https://github.com/zitadel/nextgen/commit/d1e37fa15fe46fa295a186a37475d3d65f4d7e63), [`1723424`](https://github.com/zitadel/nextgen/commit/1723424283081ec66a0ddef42e5cf79021f901d4), [`8ee794c`](https://github.com/zitadel/nextgen/commit/8ee794c99de92b816d92d7c62f6cd596557d8d23), [`6b8f589`](https://github.com/zitadel/nextgen/commit/6b8f5895f946f5d1a27a8a5e8db47247a8f22b99), [`ec02953`](https://github.com/zitadel/nextgen/commit/ec0295389af2a30dc30f1560a81ad95d58c4130c), [`d9a2319`](https://github.com/zitadel/nextgen/commit/d9a2319d54c34744703f71ea8e7d23962c07cb6d), [`dcd4d0b`](https://github.com/zitadel/nextgen/commit/dcd4d0b2aaf137cde0b6b48d2b6e1bc5e21a0734), [`e6a7f7e`](https://github.com/zitadel/nextgen/commit/e6a7f7e7f34820b2c737579b37b389f4590786ce), [`2096166`](https://github.com/zitadel/nextgen/commit/2096166335c7897ecdede94d4f6c5c6d51278598), [`ff6bc2c`](https://github.com/zitadel/nextgen/commit/ff6bc2ca039753480755b50ea19edfd2af0ebd68), [`6be5a60`](https://github.com/zitadel/nextgen/commit/6be5a60658125ef83effcef507b4ecbaf2c52592), [`ff80c61`](https://github.com/zitadel/nextgen/commit/ff80c61b584eac0a67b049c4df0efcfd26ed821e), [`03b40ae`](https://github.com/zitadel/nextgen/commit/03b40ae22d783d15f26a149eefa471472bbed675), [`b00aa26`](https://github.com/zitadel/nextgen/commit/b00aa26907494ce0a61df3f13f52fc353703ff67), [`5d495eb`](https://github.com/zitadel/nextgen/commit/5d495eb78feb464cf8f88844bf40b64ac9d86cd7), [`2b4cc3a`](https://github.com/zitadel/nextgen/commit/2b4cc3a03b99e6f7a424a0b964d215e53df8bacd)]:
  - @zitadel/components@0.12.0
  - @zitadel/sdk-core@0.12.0
  - @zitadel/sdk-react@0.12.0

## 0.11.0

### Minor Changes

- [#3717](https://github.com/zitadel/nextgen/pull/3717) [`bcdb702`](https://github.com/zitadel/nextgen/commit/bcdb702cb3a11bf5c9e96ffac06cd2640f29432d) - Every UI SDK exports hooks for the signed-in person's own data: the profile, sessions, passkeys, linked identities, consents, password state, personal access tokens, teams and projects. Each hook reads through a shared nanostores store in `@zitadel/sdk-core`, so the page makes one request per resource and every component that uses it shows the same answer. Every meta-framework SDK re-exports the same hooks from its components entry, and its server entry exports `getMe`, which reads the same data on the server: it resolves to `null` when nobody is signed in, and otherwise to an object with one method per hook, such as `profile()` or `sessions()`, which takes the hook's options and resolves with the hook's data. `@zitadel/sdk-core/me` holds the shared read behind it. Writes are not exposed yet.

- [#3490](https://github.com/zitadel/nextgen/pull/3490) [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3) - Every UI SDK now reads who is signed in the same way: `useSession()` in every UI SDK except `sdk-angular`, which has `injectSession()`. Each returns the session's status, identity, error and `isRefreshing` in its framework's reactive form, with `refresh()`, and shares one server read across the page. The meta-framework SDKs that re-export widgets re-export the same hook and session names. Each SDK also exports `sessionStore()` and the `ZitadelSession*` types.
  
  **Breaking:** `@zitadel/sdk-react` no longer exports the one-shot `getSession()`: read the session with `useSession()` in a component or `sessionStore()` outside one. In `sdk-next`, the server read `auth()` is now `getAuth()`, and the browser `getSession()` of `@zitadel/sdk-next/session` is gone: read the session in the browser with `useSession()` or `sessionStore()` from `@zitadel/sdk-next/components`. Unlike the old `getSession()`, they take no project from `NEXT_PUBLIC_ZITADEL_PROJECT_ID`: without `configureZitadel()` or a `projectId`, they report `error`.

- [#1937](https://github.com/zitadel/nextgen/pull/1937) [`e9a9c16`](https://github.com/zitadel/nextgen/commit/e9a9c16196006cb12ace72a5705243517e4bac68) - `<zitadel-session>` and `<zitadel-logout>` now fire `zitadel-session-error` when loading the session or signing out fails with anything other than the backend's no-session answer. The detail is `{ status?, code?, message, phase }`, with `phase` set to `"load"` or `"signout"`, and the SDKs surface it as an `onSessionError` callback (`onSessionError$` in Qwik), typed as `ZitadelSessionErrorDetail`. A failed load shows its error in the session card; the avatar menu stays hidden.

- [#3490](https://github.com/zitadel/nextgen/pull/3490) [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3) - Every UI SDK adds a user hook for code that only needs who is signed in: `useUser()` in every UI SDK except `sdk-angular`, which has `injectUser()`. It shares the one session read of the page, so a page that uses both the session and user hooks causes one request, and it returns the signed-in user with the same status rules as the session hook. The meta-framework SDKs re-export it, and `sdk-core` exports `userStore()` for the same read. The hooks and the store take no arguments: they read the project that `configureZitadel()` set up in the browser page, the same as the session hook and store.

### Patch Changes

- [#3706](https://github.com/zitadel/nextgen/pull/3706) [`6cb5d22`](https://github.com/zitadel/nextgen/commit/6cb5d2262bcdd241f8294c042d652f3037978c10) - The TanStack Start, SvelteKit, SolidStart and Qwik Router READMEs no longer say that the `ZitadelSession` card redirects a signed-out visitor on client-side navigation, which it does not.

- [#3702](https://github.com/zitadel/nextgen/pull/3702) [`049483a`](https://github.com/zitadel/nextgen/commit/049483ad5ca1f3a658e9775e12af7ae856cfe660) - A signed-out visit to the protected profile page in a TanStack Start app now returns the visitor to that page after sign-in when they reach it through an in-app link. Before, the link sent them to a bare `/login` and they lost the page they had asked for.
  
  **Upgrading existing apps:** `src/routes/profile.tsx` written by an earlier `zitadel setup` still redirects to a bare `/login`. In its `beforeLoad`, pass `{ location }` and change the redirect to `throw redirect({ to: "/login", search: { next: location.publicHref } })`.
- Updated dependencies [[`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`3b016ea`](https://github.com/zitadel/nextgen/commit/3b016ea55018c4e276546e2e407082f46cf6daf4), [`39f39d3`](https://github.com/zitadel/nextgen/commit/39f39d369d56e457fb29e49713f0a1aec670486f), [`9c59214`](https://github.com/zitadel/nextgen/commit/9c5921445b32de8b310fc4da9c6b720a2962eab5), [`52469a2`](https://github.com/zitadel/nextgen/commit/52469a2bb2fa6c2e86972df6bc321e99c6b52b49), [`37e512b`](https://github.com/zitadel/nextgen/commit/37e512b7fd5756fedd031a6be316663814b2cade), [`98496e9`](https://github.com/zitadel/nextgen/commit/98496e9b0b5f90a10ef0319ccbb3e0dbee728805), [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802), [`f16e40a`](https://github.com/zitadel/nextgen/commit/f16e40a4d00bf435dc70899ff19140015f4871f9), [`bcdb702`](https://github.com/zitadel/nextgen/commit/bcdb702cb3a11bf5c9e96ffac06cd2640f29432d), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3), [`e9a9c16`](https://github.com/zitadel/nextgen/commit/e9a9c16196006cb12ace72a5705243517e4bac68), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3), [`3392a0d`](https://github.com/zitadel/nextgen/commit/3392a0d4ca3c841181cbca867fc2b055e8664791), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3)]:
  - @zitadel/components@0.11.0
  - @zitadel/sdk-core@0.11.0
  - @zitadel/sdk-react@0.11.0

## 0.10.0

### Minor Changes

- [#3321](https://github.com/zitadel/nextgen/pull/3321) [`ac5e295`](https://github.com/zitadel/nextgen/commit/ac5e2955e230bc45339b3d8293f43ad6832ef1eb) - Every SDK now has a warning-free API reference that documents each export, prop, event and option, and exports the same names for the same things. Each framework SDK also exports the widgets of its UI SDK from a `./components` entry, so an app imports everything for its framework from one package. The Angular components use signal inputs and outputs.
  
  **Breaking:** the names that carried the alpha codename now say Zitadel: `createNextgenHandle`, `createNextgenOnRequest`, `createNextgenRequestMiddleware`, `createNextgenMiddleware` and `nextgenMiddleware` are `createZitadelHandle`, `createZitadelOnRequest`, `createZitadelRequestMiddleware`, `createZitadelMiddleware` and `zitadelMiddleware`; `NextgenSession` is `ZitadelAuthSession`; `NextgenMiddlewareOptions` is `ZitadelMiddlewareOptions`; `NextgenProvider` is `ZitadelProvider`; `NextgenHandle` is `ZitadelHandle`; in TanStack Start `NextgenRequestOptions`, `NextgenRequestDecision` and `handleNextgenRequest` are `ZitadelRequestOptions`, `ZitadelRequestResult` and `handleZitadelRequest`; the `nextgenAuth` key on `event.locals`, `event.context` and the Qwik shared map is `zitadelAuth`; the internal header is `x-zitadel-auth-token`; the Qwik Router route file is `plugin@zitadel.ts`; and the Nuxt module key and variables are `zitadel` and `NUXT_ZITADEL_*`, `useState("nextgen-auth")` is `useState("zitadel-auth")`, and `runtimeConfig.public.nextgenProxyPath`, `nextgenApiBase` and `NUXT_PUBLIC_NEXTGEN_*` are `zitadelProxyPath`, `zitadelApiBase` and `NUXT_PUBLIC_ZITADEL_*`. A Nuxt app that keeps any old Nuxt name now fails to build or to start instead of losing its `protectedRoutes`. The legacy `__nextgen_session` cookie is no longer handled; the server already refuses that name. The `/__nextgen` proxy path is unchanged. Also: `@zitadel/sdk-tanstack-start/react` is `@zitadel/sdk-tanstack-start/components`; the Angular classes lose their `Component` suffix and need Angular 19 or newer (`zitadel setup` now refuses Angular 17 and 18); their inputs are read-only signals (`input()`), so code that assigned an input directly (`component.project = value`) must bind it in a template or call `setInput`, and code that read it as a plain value reads `component.project()`; `ZitadelLoginProps` and its siblings are one type per widget, and in Angular they are the inputs only; the flow types come from `@zitadel/sdk-core` (`ZitadelFlowPurpose`, `ZitadelFlowStep`, `ZitadelFlowBehavior`) instead of the generated client; every UI SDK no longer re-exports `ZitadelLoginConfig`, `ZitadelLogoutConfig`, `ZitadelSessionConfig`, the `*Handlers` types, `ZitadelNavigationDetail` or the wrapper attribute types (`ZitadelWidgetAttributes`, `WithZitadelWidgetAttributes`, `Zitadel*ReactProps` and `Zitadel*SvelteProps`); the config, handler and navigation types are in `@zitadel/sdk-core/types`; the `./components` entry of `@zitadel/sdk-tanstack-start` no longer re-exports the session, event and widget-name types; and the helper types `ZitadelWidgetName`, `ZitadelWidgetTag`, `ZitadelStandardAttributeName`, `ZitadelStandardAttributes`, `ZitadelStandardAttributeProps` and the `Zitadel*EventMap` interfaces are no longer exported. The `getSession` option type of `@zitadel/sdk-next` is the `@zitadel/sdk-core` type, which is not a breaking change. Angular's `configureZitadel` is now the shared one, which registers the project once and returns the first handle if it is called again with different values. Every exported type of every SDK now carries the `Zitadel` prefix, so it no longer collides with the types of an app or of an auth library. The most visible renames are `AuthResult` to `ZitadelAuthResult`, `AuthState` to `ZitadelAuthState`, `UnauthState` to `ZitadelUnauthState`, `ClientAuthResult` to `ZitadelClientAuthResult`, `ClientSession` to `ZitadelClientSession`, `AuthOptions` to `ZitadelAuthOptions`, `ProxyHandler` to `ZitadelProxyHandler` and `SessionStore` to `ZitadelSessionStore`.
  
  **Breaking in `@zitadel/components`:** a login flow navigates only to an `http` or `https` URL, so a custom-scheme `redirect_uri` such as `myapp://callback` now fails instead of navigating; `ZitadelFlowStep` is now `name`, `purpose`, `notice` and `error`, so code that reads `step.redirect_url` or `step.fields` fails to compile; `ZitadelRuntimeInput` is `ZitadelRuntimeOptions`; and the sanitiser removes every `on*` attribute, also from `zl-*` elements.
  
  **Behavior:** the login redirect of `@zitadel/sdk-qwik-router` is an absolute URL like the other server SDKs, a proxied redirect keeps a path that starts with several slashes on the origin of the app, and the proxy sends the project secret only on a handoff exchange that the browser marks `Sec-Fetch-Site: same-origin`, or, from an older browser that sends no such header, with an `Origin` that names the host of the app, so a page on another site can no longer sign a visitor in as someone else through the proxy. The Nuxt settings `protectedRoutes`, `ignoredRoutes`, `allowedAlgorithms`, `allowedTokenTypes` and `audience` also accept a comma-separated string. Also: an empty `url` or `projectSecret` now counts as unset in every server SDK and falls back to the next source, `projectSecret` is an option of every server SDK except the Nuxt module, and `protectedRoutes` also matches the percent-decoded path, so `/%61dmin` is protected like `/admin`.
  
  **Breaking in `@zitadel/sdk-core`:** `requiresProjectSecret` takes the request headers as a third argument, `validateOpaqueSessionToken` is removed, `checkOpaqueSessionToken`, `serverSessionCookieName` and `sessionCookieName` take one options object, and `getSession` (also the one of `@zitadel/sdk-next`) throws a `ZitadelRuntimeError` with a `code` instead of a plain `Error`.
  
  **Upgrading:** rename these in your app, or scaffold it again; `zitadel upgrade` does not rename them for you. `@zitadel/api` moves from the dependencies of the SDKs to their development dependencies, and no value export changed.

- [#3334](https://github.com/zitadel/nextgen/pull/3334) [`17e7bf4`](https://github.com/zitadel/nextgen/commit/17e7bf4da6b821b66a3845db90f2e9863ac917ad) - The server SDKs' proxy now serves the metadata of your project's OAuth issuer at `/.well-known/oauth-authorization-server/__nextgen/oauth/<project id>`, and tells the server its proxy path and your `loginPath` on every request, so an authorization request lands on your login page. OAuth paths of any other project answer `404`.
  
  **Upgrading a Next.js app:** if you narrowed the middleware's `matcher`, add `/.well-known/oauth-authorization-server/:path*` to it.

### Patch Changes

- [#3438](https://github.com/zitadel/nextgen/pull/3438) [`36e026f`](https://github.com/zitadel/nextgen/commit/36e026f56078a129e12d4e7cef8963d8d8e55dd8) - `@zitadel/sdk-core`, `@zitadel/sdk-qwik-router`, `@zitadel/sdk-solid-start`, `@zitadel/sdk-sveltekit` and `@zitadel/sdk-tanstack-start` now ship minified JavaScript with source maps and one type declaration file per source file. What they export is unchanged, except that `@zitadel/sdk-core/types` no longer declares three internal names (`NATIVE_NAMES`, `STANDARD_NAMES`, `NativeName`) that never existed at runtime.
- Updated dependencies [[`e96a106`](https://github.com/zitadel/nextgen/commit/e96a1064af04ce779f288a806ede9aca19937c3b), [`3f9bf79`](https://github.com/zitadel/nextgen/commit/3f9bf79fc600b5c935e1e6a55c804983293b9a73), [`36e026f`](https://github.com/zitadel/nextgen/commit/36e026f56078a129e12d4e7cef8963d8d8e55dd8), [`44f8d9b`](https://github.com/zitadel/nextgen/commit/44f8d9b3a0583517eab198ddd8075e7f9ad12c61), [`64490c2`](https://github.com/zitadel/nextgen/commit/64490c22d081dd8ff25fd723cb1cfc5fb3b5a110), [`462cc41`](https://github.com/zitadel/nextgen/commit/462cc412b8369062597233d8a473389a2490f818), [`7c526cd`](https://github.com/zitadel/nextgen/commit/7c526cd0f9ba3d69c2b10d0d67530e9fb2f93ceb), [`7c699e1`](https://github.com/zitadel/nextgen/commit/7c699e18cef5a6806a2aea0b690573bcace19d89), [`ac5e295`](https://github.com/zitadel/nextgen/commit/ac5e2955e230bc45339b3d8293f43ad6832ef1eb), [`2205192`](https://github.com/zitadel/nextgen/commit/220519230e4d93d04e9c4162390c02e5fff6b6ae), [`17e7bf4`](https://github.com/zitadel/nextgen/commit/17e7bf4da6b821b66a3845db90f2e9863ac917ad)]:
  - @zitadel/components@0.10.0
  - @zitadel/sdk-core@0.10.0
  - @zitadel/sdk-react@0.10.0

## 0.9.0

### Patch Changes

- Updated dependencies []:
  - @zitadel/api@0.9.0
  - @zitadel/components@0.9.0
  - @zitadel/sdk-core@0.9.0
  - @zitadel/sdk-react@0.9.0

## 0.8.0

### Patch Changes

- Updated dependencies [[`727e952`](https://github.com/zitadel/nextgen/commit/727e952a78b789189552b2cb77a683711790737c), [`51050fc`](https://github.com/zitadel/nextgen/commit/51050fc1b8d164c0a532db5ced883c887780326d), [`44bd34c`](https://github.com/zitadel/nextgen/commit/44bd34c0a460b658974566bc771af0ae15d041a1), [`caf1506`](https://github.com/zitadel/nextgen/commit/caf1506f461ffa52996f3811e4aeb3bf25778afe)]:
  - @zitadel/api@0.8.0
  - @zitadel/sdk-react@0.8.0
  - @zitadel/sdk-core@0.8.0
  - @zitadel/components@0.8.0

## 0.7.0

### Minor Changes

- [#3054](https://github.com/zitadel/nextgen/pull/3054) [`95e3594`](https://github.com/zitadel/nextgen/commit/95e359410545820646d25649a79faeaa2ea2f86f) - The SDK READMEs and the `zitadel` CLI's agent skill now point at `@zitadel/testing`, the test kit that runs your app's end-to-end tests against a real local Zitadel server. A new guide shows how to sign seeded users in, start tests signed in and test passkeys: https://preview.zitadel.com/docs/guides/test-your-app

### Patch Changes

- Updated dependencies [[`eedebf1`](https://github.com/zitadel/nextgen/commit/eedebf10695859770992487f65bdd73a1acb8ac4), [`92df356`](https://github.com/zitadel/nextgen/commit/92df35690cce6e742689556a1b9cce8f02bf9259), [`abe0207`](https://github.com/zitadel/nextgen/commit/abe02078fe2d7679a0bf76f7121ee74059e076fb), [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0), [`050f361`](https://github.com/zitadel/nextgen/commit/050f361d28a0e6f900bc00e47a461b0938cd54e1), [`0860713`](https://github.com/zitadel/nextgen/commit/086071351ac81424f2b53e810d1173dd8389cd9e), [`3d6fba7`](https://github.com/zitadel/nextgen/commit/3d6fba7485989700f730319527f494899df6ab1a), [`f666929`](https://github.com/zitadel/nextgen/commit/f66692920e7d324dd74c33b7272de86b6424e4b7), [`6ec4c8b`](https://github.com/zitadel/nextgen/commit/6ec4c8b55bdc3a1a1f599eefa38fbb9708d0e3bd), [`adf0112`](https://github.com/zitadel/nextgen/commit/adf0112b58fab5c5fb6eba233680a74f9a566d32), [`15afc63`](https://github.com/zitadel/nextgen/commit/15afc6395b3f0f07a0578a2235c32c371fdfd5ab), [`b66b18f`](https://github.com/zitadel/nextgen/commit/b66b18f08de82f858fa5e3a8d4f703e4476e51e4), [`06d55b4`](https://github.com/zitadel/nextgen/commit/06d55b49e70b3193da5cc2bb668134772707488e), [`d74c989`](https://github.com/zitadel/nextgen/commit/d74c989193ff87eca616365a0d5c66d1f5c3466c), [`7d1dfa6`](https://github.com/zitadel/nextgen/commit/7d1dfa61b17b31c576eeb114eadd9bcb1662e696), [`8bac5fd`](https://github.com/zitadel/nextgen/commit/8bac5fde36160591dbff98e8d79be4d030484469), [`95e3594`](https://github.com/zitadel/nextgen/commit/95e359410545820646d25649a79faeaa2ea2f86f), [`8ff8273`](https://github.com/zitadel/nextgen/commit/8ff8273110523e15480118027b97b68ae3bbe3f6), [`6b7fd1e`](https://github.com/zitadel/nextgen/commit/6b7fd1e437a28654bfd92207ba3bd731852e8bce)]:
  - @zitadel/api@0.7.0
  - @zitadel/components@0.7.0
  - @zitadel/sdk-react@0.7.0
  - @zitadel/sdk-core@0.7.0

## 0.6.0

### Patch Changes

- Updated dependencies [[`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e), [`bcd9413`](https://github.com/zitadel/nextgen/commit/bcd9413e7f1065cde76afb4149fddadd3e843cb6), [`c52126e`](https://github.com/zitadel/nextgen/commit/c52126ed0bad6656dc97d582628479075a476bb1), [`b665fe5`](https://github.com/zitadel/nextgen/commit/b665fe5229180cbc604b6e57085b73236160df94), [`81df24d`](https://github.com/zitadel/nextgen/commit/81df24d34accdf7a135d2930103a7812899b3401), [`71a0eea`](https://github.com/zitadel/nextgen/commit/71a0eeaaa47a72a6ef3f35e78cb3fcf2a688124b), [`d4e7203`](https://github.com/zitadel/nextgen/commit/d4e720361e3428eb0454aafff9c0d37e89ad2824)]:
  - @zitadel/api@0.6.0
  - @zitadel/components@0.6.0
  - @zitadel/sdk-core@0.6.0
  - @zitadel/sdk-react@0.6.0

## 0.5.0

### Patch Changes

- Updated dependencies [[`1332c85`](https://github.com/zitadel/nextgen/commit/1332c85f4211617f19e1d49e02fa5f7c02e7223c), [`7f2568d`](https://github.com/zitadel/nextgen/commit/7f2568d166800273f7aaa42a3e5a2c6fcb5d5cf0), [`1746222`](https://github.com/zitadel/nextgen/commit/174622246ec30e7291ef86610599b865976fe87b), [`f818392`](https://github.com/zitadel/nextgen/commit/f81839289a21eb653f4dbabd361d97ad769efdf6), [`cbab822`](https://github.com/zitadel/nextgen/commit/cbab822b77f9c9dc5d53cf985a983df95cabfa99), [`69df981`](https://github.com/zitadel/nextgen/commit/69df981d45891196b2146156d80d598b1b350560), [`3b7660e`](https://github.com/zitadel/nextgen/commit/3b7660e807ad5c97604b39ac8df3f0425705901a), [`1420ccb`](https://github.com/zitadel/nextgen/commit/1420ccb257b7acae0d055c81c3886f1e8155a268), [`f76173b`](https://github.com/zitadel/nextgen/commit/f76173bf6a4de80a8eb0c49692df1e21c1497e61), [`48d8872`](https://github.com/zitadel/nextgen/commit/48d88726409a2e414c5b9d9999d2c5701493788a), [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db), [`e7799e9`](https://github.com/zitadel/nextgen/commit/e7799e933cd71dfea188724944d3f8369d952121), [`8f490a4`](https://github.com/zitadel/nextgen/commit/8f490a426b96120cb0aafd38b9995bb47332eede), [`503e27b`](https://github.com/zitadel/nextgen/commit/503e27b9017ac0bbf93e785f94b36c32ba361bfd)]:
  - @zitadel/api@0.5.0
  - @zitadel/components@0.5.0
  - @zitadel/sdk-core@0.5.0
  - @zitadel/sdk-react@0.5.0

## 0.4.0

### Minor Changes

- [#2488](https://github.com/zitadel/nextgen/pull/2488) [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da) - The session cookie is now `__Host-zitadel_session`, which a browser accepts only from Zitadel's own host over https, so another site under the same domain can no longer plant a session. On `http://localhost` it is `zitadel_session`, so sign-in keeps working in Safari. An app's own, behind a server SDK or dev proxy, adds `_<project id>`.
  
  **Breaking:** every browser signs in again: cookies named `__nextgen_session` are no longer read. Update the server, the server SDKs, the CLI and `@zitadel/testing` together; an SDK from before this release keeps no session with this server, nor the other way round. In `@zitadel/testing`, `SESSION_COOKIE_NAME` is `__Host-zitadel_session`, and `sessionCookieName(projectId, url)` and the new `browserSessionCookieName(url)` name the cookies for the app's URL. `zitadel doctor` fails on the dev proxy of a single-page app set up before this release until `zitadel doctor --fix` updates it.

### Patch Changes

- Updated dependencies [[`0a00b60`](https://github.com/zitadel/nextgen/commit/0a00b60ad40068b39ecb1a4eb9b988f7276d2924), [`79d8dd0`](https://github.com/zitadel/nextgen/commit/79d8dd01660b5bb7a2d936aa330c3d591a8d3954), [`eb363f0`](https://github.com/zitadel/nextgen/commit/eb363f04586c594ae893253a6089b21e6e2e390a), [`26097dd`](https://github.com/zitadel/nextgen/commit/26097dd104c9b6fd6b9e8183921464b54f851a10), [`1ca73bd`](https://github.com/zitadel/nextgen/commit/1ca73bdeb158ad7b9f947e9c0b795cab33d93195), [`eaa07c3`](https://github.com/zitadel/nextgen/commit/eaa07c36f3c76a963214faa8a230f3befa2cff9b), [`665ea7d`](https://github.com/zitadel/nextgen/commit/665ea7db04c57c3abe2b9d60030fcd68f6339e15), [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da)]:
  - @zitadel/api@0.4.0
  - @zitadel/sdk-core@0.4.0
  - @zitadel/components@0.4.0
  - @zitadel/sdk-react@0.4.0

## 0.3.0

### Patch Changes

- Updated dependencies [[`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3), [`bc22739`](https://github.com/zitadel/nextgen/commit/bc22739b93d9575f7a278098569df5cecbdf8f15), [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3)]:
  - @zitadel/api@0.3.0
  - @zitadel/components@0.3.0
  - @zitadel/sdk-core@0.3.0
  - @zitadel/sdk-react@0.3.0

## 0.2.0

### Patch Changes

- [#2328](https://github.com/zitadel/nextgen/pull/2328) [`31ef6c1`](https://github.com/zitadel/nextgen/commit/31ef6c1ec87540b0ac5f7b54e6087c67aded32e1) - The packages no longer ship `.d.ts.map` files. They pointed at `src` files the packages do not publish, so an editor's go-to-definition already landed on the `.d.ts`; it still does.

- [#2381](https://github.com/zitadel/nextgen/pull/2381) [`30ba040`](https://github.com/zitadel/nextgen/commit/30ba0407c389066d46200a5805ca56850d6b15b0) - `createNextgenRequestMiddleware` now type-checks inside `createMiddleware({ type: "request" }).server(...)`, so `tsc` no longer rejects the `src/start.ts` that `zitadel setup` writes with TS2345.
- Updated dependencies [[`2d78353`](https://github.com/zitadel/nextgen/commit/2d78353e4191d576d8d163d312ae78be0e6c4341), [`53386a7`](https://github.com/zitadel/nextgen/commit/53386a7de897e2e0605495246231d42558b27e87), [`fedce7e`](https://github.com/zitadel/nextgen/commit/fedce7e399b15ebe9e1068e072f864f89ffb7bc8), [`db036a5`](https://github.com/zitadel/nextgen/commit/db036a50ad5ae80f7d7d5159ceaeecca4fb5992d), [`dcc1282`](https://github.com/zitadel/nextgen/commit/dcc1282fc30ae06735cdeb627eb013e3ec35df4f), [`c0e9b41`](https://github.com/zitadel/nextgen/commit/c0e9b417cc1814294ef337b1f9e0713553a54bd5), [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19), [`727b716`](https://github.com/zitadel/nextgen/commit/727b71610839dfd9cc214c73689940f6d29681d6), [`4bcb7c3`](https://github.com/zitadel/nextgen/commit/4bcb7c3a56d988929099e5c5431f705841963f92), [`2ecde76`](https://github.com/zitadel/nextgen/commit/2ecde76e573c125fd86b7cf7b918619426b624bd), [`89a3471`](https://github.com/zitadel/nextgen/commit/89a34712236d2edc2deb6f482b56a636726956e3), [`33918fa`](https://github.com/zitadel/nextgen/commit/33918faa4ac9300e53d43bf99b55191ba2daa07f), [`5ea7fe4`](https://github.com/zitadel/nextgen/commit/5ea7fe4f9bcaa323c67d2cd347e53e9ba9048d02), [`c21caeb`](https://github.com/zitadel/nextgen/commit/c21caeb5e6c797d092a970129eb2238884d9c9f3), [`704911f`](https://github.com/zitadel/nextgen/commit/704911f26bd82497536579ff07f334da361ecc83), [`5092d59`](https://github.com/zitadel/nextgen/commit/5092d59756c22718e3bd2c1d376a46ae48d958c8), [`31ef6c1`](https://github.com/zitadel/nextgen/commit/31ef6c1ec87540b0ac5f7b54e6087c67aded32e1)]:
  - @zitadel/api@0.2.0
  - @zitadel/components@0.2.0
  - @zitadel/sdk-core@0.2.0
  - @zitadel/sdk-react@0.2.0

## 0.1.0

### Patch Changes

- [#2170](https://github.com/zitadel/nextgen/pull/2170) [`be439bc`](https://github.com/zitadel/nextgen/commit/be439bcf12a9d3a8d7a63194f8f8ae6fe6b26987) Thanks [@mridang](https://github.com/mridang)! - The `@tanstack/react-start` peer range is now `>=1.168.10`, the first release that exports `createCsrfMiddleware`, which the generated `src/start.ts` imports. Earlier releases fail to build with it.
- Updated dependencies [[`114c32c`](https://github.com/zitadel/nextgen/commit/114c32c4a86f7b05794528b889faad159d59bf3f), [`5680eb7`](https://github.com/zitadel/nextgen/commit/5680eb76a273b722456d567f94554e828bcf55e9), [`17523dc`](https://github.com/zitadel/nextgen/commit/17523dcf8e55d9d8a07f27a05c6597749f81ef9b), [`8ef9c49`](https://github.com/zitadel/nextgen/commit/8ef9c495c97188893fd8b879c524ce8e097fa52b), [`dedd93b`](https://github.com/zitadel/nextgen/commit/dedd93ba07e58108771019e70466e858b504c374), [`1653960`](https://github.com/zitadel/nextgen/commit/16539605bbdeadbcf4d8ac2bbfa7e3e16b1af557), [`e3cd8f8`](https://github.com/zitadel/nextgen/commit/e3cd8f81111f3298b5635e31ab3c63a2ce293707), [`be96308`](https://github.com/zitadel/nextgen/commit/be96308eec43f3ffe04a62fd414a18ea2b1ccb21), [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1), [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1), [`831cb81`](https://github.com/zitadel/nextgen/commit/831cb81978e65f1b5d41b41330c31e9c43fd2030), [`3b206b2`](https://github.com/zitadel/nextgen/commit/3b206b2453cabf4da6840396f2be0e96b4ede8fa)]:
  - @zitadel/api@0.1.0
  - @zitadel/components@0.1.0
  - @zitadel/sdk-core@0.1.0
  - @zitadel/sdk-react@0.1.0

## 1.0.0-alpha.28

### Minor Changes

- [#2071](https://github.com/zitadel/nextgen/pull/2071) [`fa301b9`](https://github.com/zitadel/nextgen/commit/fa301b96daf57512cef6ffb4eb60fdd49cff33e4) Thanks [@fforootd](https://github.com/fforootd)! - The server SDKs now keep each app's session in a cookie named after its
  project, `__nextgen_session_<project id>`, instead of the `__nextgen_session`
  cookie every project on a host shared. On `localhost`, signing in to an app no
  longer signs you out of the Console of `zitadel start` or of another app, and
  signing in to the Console no longer signs you out of your apps.

  The `/__nextgen` proxy renames the cookie Zitadel sets on its way to the
  browser, sends the app's cookie to Zitadel under Zitadel's name, and passes no
  other project's session cookie on. Users who signed in before the upgrade stay
  signed in: the first time the middleware, or the widgets' session check, finds
  that the old cookie holds a session of the app's project, the session is copied
  to the new cookie. The old cookie stays until the user next signs in or out
  through the app, since the Console may share the app's project; then the proxy
  clears it, and on sign-out ends its session too, so it cannot sign the user
  back in. A response that sets a session cookie is never stored by a shared
  cache (`Cache-Control: private, no-store`). With no project configured, the
  proxy passes cookies through unchanged.

  If your server-SDK app reads the session cookie itself, or its tests set it,
  use `sessionCookieName(projectId)` (from `@zitadel/sdk-core`, or from
  `@zitadel/testing` in tests) instead of `__nextgen_session` or
  `SESSION_COOKIE_NAME`: the app's session is no longer kept there.

  `@zitadel/testing` adds `sessionCookieName(projectId)`, the cookie a server-SDK
  app keeps its session in, and `authenticatedPage` now signs its browser context
  in under both names, so it works for SPAs and server-SDK apps alike.
  `SESSION_COOKIE_NAME` stays Zitadel's own name. `@zitadel/sdk-core` adds
  `sessionCookieName`, `proxySessionCookies`, `serializeSessionCookie` and
  `SESSION_COOKIE_CACHE_CONTROL`.

- [#2076](https://github.com/zitadel/nextgen/pull/2076) [`12b3226`](https://github.com/zitadel/nextgen/commit/12b3226ca941e51534d834c23eea01a872153d9f) Thanks [@fforootd](https://github.com/fforootd)! - The server SDKs now count a session as signed in only when it belongs to the
  app's own project. A session of another project on the same server, such as a
  second app on the same host or the console of a local `zitadel start`, reads
  as signed out in `protectedRoutes`, `auth()` and `getAuth()`, and its cookie is
  left in place for the app it belongs to.

  The project comes from the new `projectId` middleware option, else
  `ZITADEL_PROJECT_ID`, else the framework's public project id variable
  (`NEXT_PUBLIC_`, `VITE_` or `PUBLIC_ZITADEL_PROJECT_ID`). `zitadel setup`
  already writes these to `.env.local`. A deployment that sets none of them must
  set `ZITADEL_PROJECT_ID`, or nobody is signed in. With `@zitadel/sdk-nuxt`, the
  public project id (`NUXT_PUBLIC_ZITADEL_PROJECT_ID`) decides unless
  `nextgen.projectId` names one, so a built server follows it at runtime. A JWT
  session token must name the project in its `aud` claim. `auth()` in
  `@zitadel/sdk-next` also takes the project of `configureZitadel()`; with
  `createProxy(config)`, pass the same project to `auth()` when it lives only in
  that handle.

  `GET /sessions/me` takes an optional `project_id` and answers a session of
  another project with `403 sess.project_mismatch`. The SDKs send it, and so do
  `getSession()` in `@zitadel/sdk-next`, `<zitadel-session>`, `<zitadel-logout>`
  and the console. `getSession()` takes the project from its `projectId` option,
  `configureZitadel()` or `NEXT_PUBLIC_ZITADEL_PROJECT_ID`, and without one reads
  as signed out. Signing out with `<zitadel-logout>` or `<zitadel-session>` no
  longer ends another project's session. The `AGENTS.md` guidance that
  `zitadel setup` writes now tells agents to read the session this way.

  A Bearer token that is not this app's no longer decides what happens to the
  session cookie that came with it: the cookie is judged, and cleared only when
  the backend refuses it, on its own.

  In `@zitadel/api`, `getMySession()` now takes its query parameters first: call
  `getMySession(undefined, init)` where you called `getMySession(init)`. In
  `@zitadel/sdk-core`, `checkOpaqueSessionToken()` and
  `validateOpaqueSessionToken()` take the project id as a fourth argument, and
  `resolveSession()` is the one implementation of these rules behind every server
  SDK's middleware.

  The `@zitadel/sdk-next` middleware also no longer lets a session that has not
  finished signing in through `protectedRoutes`.

- [#2075](https://github.com/zitadel/nextgen/pull/2075) [`f64c9c4`](https://github.com/zitadel/nextgen/commit/f64c9c46b0475e143abd68c2c16e67f134773f08) Thanks [@mridang](https://github.com/mridang)! - The ZitadelLogin, ZitadelLogout and ZitadelSession wrappers of the React, Vue, Svelte, Solid and Qwik SDKs now pass the standard HTML attributes (class, style, id, title, slot, hidden, role, tabindex, data-* and aria-*) to the widget element, so an app can position, style and label a widget without an extra wrapper element, and their props types accept exactly those attributes besides the widget's own props. All five use one definition, standardAttributes in @zitadel/sdk-core/types, which also exports the widgetTags constant that names the three widget elements. This changes behaviour for React and Vue callers: those wrappers used to pass every extra prop or attribute on to the element, and now pass only the standard attributes, so a prop such as an event handler, srcdoc or part no longer reaches the element. In Svelte, removing the title prop leaves title="null" on the element. In Angular the component tag already carries the standard attributes, so that SDK is unchanged. The TanStack Start entry re-exports the new React types.

### Patch Changes

- [#2077](https://github.com/zitadel/nextgen/pull/2077) [`7c3d3dc`](https://github.com/zitadel/nextgen/commit/7c3d3dc557c3be1626c732e61221e33a180e4718) Thanks [@fforootd](https://github.com/fforootd)! - The SvelteKit, SolidStart, Qwik Router and TanStack Start SDKs describe themselves as helpers for Zitadel, in their npm description and README, instead of for "Nextgen Auth".

- [#2097](https://github.com/zitadel/nextgen/pull/2097) [`fce5b01`](https://github.com/zitadel/nextgen/commit/fce5b01506a1941f743c25a51a4011955c7b9bd8) Thanks [@mridang](https://github.com/mridang)! - A `ZITADEL_URL` or `url` option that ends in a slash no longer breaks sign-in. Previously the SDKs requested `//auth/keys` and `//sessions/me` and rejected every token on an issuer mismatch; they now join the backend address and the path properly, and the issuer check stays strict against the address without its trailing slash.

- [#2066](https://github.com/zitadel/nextgen/pull/2066) [`84fe57b`](https://github.com/zitadel/nextgen/commit/84fe57b9b179a144aa2cf21992754c02760b58d6) Thanks [@mridang](https://github.com/mridang)! - The Next.js and TanStack Start proxies no longer take the client address from a request's own `x-real-ip` header, which any caller could set. The address appended to `X-Forwarded-For` now comes only from what the runtime provides, as it already does in the other server SDKs.

- [#2099](https://github.com/zitadel/nextgen/pull/2099) [`20e5433`](https://github.com/zitadel/nextgen/commit/20e5433792cb70a515ad3e22730d8b1ae6dbee74) Thanks [@mridang](https://github.com/mridang)! - The TanStack Start react entry now registers the widgets and re-exports `businessLocales` from `@zitadel/components` itself, like every other client entry, and `@zitadel/sdk-react` no longer needs a type cast to hide element keys from `createComponent`.

- Updated dependencies [[`0f4b901`](https://github.com/zitadel/nextgen/commit/0f4b901f60f2ed20bff71e321564d3b1fc187eab), [`4efca9c`](https://github.com/zitadel/nextgen/commit/4efca9c361ecf7d7806d6147ca3e2e6a31241e23), [`20e5433`](https://github.com/zitadel/nextgen/commit/20e5433792cb70a515ad3e22730d8b1ae6dbee74), [`20e5433`](https://github.com/zitadel/nextgen/commit/20e5433792cb70a515ad3e22730d8b1ae6dbee74), [`437c7f1`](https://github.com/zitadel/nextgen/commit/437c7f127395ac45c8b014948c627516c1f9b4af), [`fce5b01`](https://github.com/zitadel/nextgen/commit/fce5b01506a1941f743c25a51a4011955c7b9bd8), [`fa301b9`](https://github.com/zitadel/nextgen/commit/fa301b96daf57512cef6ffb4eb60fdd49cff33e4), [`628e101`](https://github.com/zitadel/nextgen/commit/628e101e5c254ab8bdaca830fc6e4acbd084b41e), [`12b3226`](https://github.com/zitadel/nextgen/commit/12b3226ca941e51534d834c23eea01a872153d9f), [`5bf2573`](https://github.com/zitadel/nextgen/commit/5bf257321b290dc54befe3a32b4c39027bd25a2b), [`20e5433`](https://github.com/zitadel/nextgen/commit/20e5433792cb70a515ad3e22730d8b1ae6dbee74), [`f65cebe`](https://github.com/zitadel/nextgen/commit/f65cebe8142daaab33882a8ae22822a75bd94e6f), [`e90dade`](https://github.com/zitadel/nextgen/commit/e90dade940d52ce4827ed63d0171d0de68cf2959), [`f64c9c4`](https://github.com/zitadel/nextgen/commit/f64c9c46b0475e143abd68c2c16e67f134773f08)]:
  - @zitadel/api@1.0.0-alpha.28
  - @zitadel/components@1.0.0-alpha.28
  - @zitadel/sdk-react@1.0.0-alpha.28
  - @zitadel/sdk-core@1.0.0-alpha.28

## 1.0.0-alpha.27

### Patch Changes

- [#2069](https://github.com/zitadel/nextgen/pull/2069) [`eec415d`](https://github.com/zitadel/nextgen/commit/eec415d551befd25e3e057b36274fed31743db20) Thanks [@fforootd](https://github.com/fforootd)! - A Zitadel outage or a slow response no longer signs your users out of your app. The middleware of `@zitadel/sdk-next`, `@zitadel/sdk-nuxt`, `@zitadel/sdk-sveltekit`, `@zitadel/sdk-solid-start`, `@zitadel/sdk-qwik-city` and `@zitadel/sdk-tanstack-start` checks the session cookie against `GET /sessions/me`, and cleared every `__nextgen*` cookie whenever that check failed, a `500`, a timeout or a network error included. It now clears them only when Zitadel refuses the session: a `401`, or a `404` for a session that is gone. When the check gets no answer it can act on, the request renders signed out but keeps its cookie, and a protected route answers `503 Service Unavailable` instead of redirecting a user who may well be signed in to the login page; the next request checks again. `@zitadel/sdk-core/middleware` exports the check as `checkOpaqueSessionToken`, which tells a refused session apart from one Zitadel could not judge.

- [#2055](https://github.com/zitadel/nextgen/pull/2055) [`bdf4347`](https://github.com/zitadel/nextgen/commit/bdf4347950868e3c35d3e6109d48f16dbe17781d) Thanks [@fforootd](https://github.com/fforootd)! - Signing in from a deep link now brings you back with its query string. The middleware of `@zitadel/sdk-next`, `@zitadel/sdk-nuxt`, `@zitadel/sdk-sveltekit`, `@zitadel/sdk-solid-start`, `@zitadel/sdk-qwik-city` and `@zitadel/sdk-tanstack-start` sent a signed-out visit to `/dashboard?tab=billing` to `/login?next=%2Fdashboard`, so the filters and tabs in the link were lost after sign-in. It now keeps the query in `next` (`/login?next=%2Fdashboard%3Ftab%3Dbilling`), and `<zitadel-login>` returns to `/dashboard?tab=billing`. A `next` parameter on the visited URL itself is left out, so one login redirect never nests inside another. `@zitadel/sdk-core/middleware` exports the rule as `loginRedirectUrl(loginPath, requestUrl)` for custom integrations.

- Updated dependencies [[`eec415d`](https://github.com/zitadel/nextgen/commit/eec415d551befd25e3e057b36274fed31743db20), [`bdf4347`](https://github.com/zitadel/nextgen/commit/bdf4347950868e3c35d3e6109d48f16dbe17781d), [`bdf4347`](https://github.com/zitadel/nextgen/commit/bdf4347950868e3c35d3e6109d48f16dbe17781d)]:
  - @zitadel/sdk-core@1.0.0-alpha.27
  - @zitadel/components@1.0.0-alpha.27
  - @zitadel/sdk-react@1.0.0-alpha.27
  - @zitadel/api@1.0.0-alpha.27

## 1.0.0-alpha.26

### Minor Changes

- [#373](https://github.com/zitadel/nextgen/pull/373) [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7) Thanks [@mridang](https://github.com/mridang)! - Add SvelteKit, TanStack Start, SolidStart and Qwik City meta-framework SDKs, mirroring sdk-next and sdk-nuxt. Each ships a server integration that proxies `/__nextgen/*` to the auth backend (attaching the project secret to the `POST /sessions/exchange` handoff only, and forwarding the identity-provider callback's redirect onto the app), verifies the session JWT via JWKS with the Web Crypto API, and redirects unauthenticated requests on protected routes, plus a `getAuth` helper. The SvelteKit, SolidStart and Qwik City SDKs are server-only; their pages render the login, logout and session widgets with the matching framework component SDK (`@zitadel/sdk-svelte`, `@zitadel/sdk-solid`, `@zitadel/sdk-qwik`). The server glue uses each framework's native primitive: a SvelteKit `handle` hook (`createNextgenHandle`), a SolidStart `onRequest` middleware (`createNextgenMiddleware`), a Qwik City `RequestHandler` (`createNextgenOnRequest`), and a TanStack Start request middleware (`createNextgenRequestMiddleware`, with the framework-agnostic `handleNextgenRequest` core exported too). All JWT verification and proxy logic is shared from `@zitadel/sdk-core`.

  Like the Nuxt SDK, these SDKs sign in only a session that names a user. The backend sets the session cookie before a sign-in verifies any factor, so an anonymous session reads as signed out, and its cookie is kept so its sign-in can still complete. The signed-in session carries the user's `identifier`, `identifierProperty` and `display`, and a dead session cookie is cleared on every unauthenticated response. `protectedRoutes` guards full page loads, while the `ZitadelSession` card covers client-side navigation; each README shows how to guard a page on the server before it renders: a `+page.server.ts` load in SvelteKit, a preloaded server query in SolidStart, a `routeLoader$` in Qwik City and a `beforeLoad` server function in TanStack Start.

  `@zitadel/sdk-core/middleware` exports `validateOpaqueSessionToken`, the backend session check these SDKs share, and `requiresProjectSecret`, the rule that only the `POST /sessions/exchange` handoff carries the project secret.

  `@zitadel/sdk-tanstack-start` also ships the widgets, so a TanStack Start app installs no other Zitadel package. Its `/react` entry exports `@zitadel/sdk-react`'s `ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` components (every event callback, `children` slots and the signed-in session card), `businessLocales`, and every type `@zitadel/sdk-react` exports, such as `ZitadelFlowCompleteDetail` for typing a callback. Because TanStack Start server-renders every route, the components render nothing on the server and during hydration and mount right after with every prop in place, so a widget never starts a flow with its defaults. The `/client` entry exports `configureZitadel`, `getApi` and `getZitadelConfig`. The README's `src/start.ts` example registers `createCsrfMiddleware` ahead of auth, because adding that file turns off TanStack Start's automatic CSRF protection for server functions.

  sdk-sveltekit peers `@sveltejs/kit` `^2.0.0 || ^3.0.0` and `svelte` `^5.0.0`, the Svelte range `@zitadel/sdk-svelte` supports. sdk-solid-start peers `solid-js` `^1.8.0`, the range `@zitadel/sdk-solid` supports.

  sdk-qwik-city targets Qwik 2: it peers `@qwik.dev/core` and `@qwik.dev/router` (`^2.0.0-beta.45`), like `@zitadel/sdk-qwik`, whose widgets its pages render. A Qwik 1 City app (`@builder.io/qwik-city`) must migrate to `@qwik.dev/*` first. It reads `ZITADEL_URL` and `ZITADEL_PROJECT_SECRET` per request from Qwik City's `ev.env`, which carries `.env.local`, falling back to `process.env`.

  The CLI now detects, scaffolds, and integrates all four meta-frameworks end to end. New detectors recognise SvelteKit (`@sveltejs/kit`), SolidStart (`@solidjs/start`), Qwik City on Qwik 2 (`@qwik.dev/router`) and TanStack Start (`@tanstack/react-start`) and run before their base-SPA detectors so a meta-framework app is no longer mistaken for a bare SPA (the React detector now also excludes TanStack Start). Each gains a scaffolder and a patcher that wires the framework-native server entrypoint (`src/hooks.server.ts`; `src/middleware.ts` registered via the `solidStart()` plugin in `vite.config.ts`; `src/routes/plugin@nextgen.ts`; and a `src/start.ts` request middleware respectively), the landing/login/register/profile routes rendering the widgets from the framework component SDK (from `@zitadel/sdk-tanstack-start/react` for TanStack Start), the public project-id env var, and the matching `@zitadel/sdk-*` dependency. SvelteKit pages read the project id from `VITE_ZITADEL_PROJECT_ID`, which setup seeds in `.env.local`. The generated `/profile` page renders the "signed in as" session card with sign-out, and `setup --use-case business` wires the `businessLocales` work-email copy into the login and register pages. Setup pins the app's `dev` script to the port it registers as the project's origin, with `--strictPort`, and refuses a SolidStart 1 app up front with the reason. `doctor` treats the auth entrypoint, and SolidStart's `vite.config` middleware registration, as managed infrastructure and fails when either is missing.

- [#373](https://github.com/zitadel/nextgen/pull/373) [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7) Thanks [@mridang](https://github.com/mridang)! - Add an Agent Skill for each of the SvelteKit, SolidStart, Qwik City and TanStack Start SDKs, and route to them from the top-level `zitadel` skill. Like the other per-framework skills they are distributed through the repo, not npm, and each teaches the integration pattern while pointing at the installed package's README and types for exact APIs.

### Patch Changes

- [#373](https://github.com/zitadel/nextgen/pull/373) [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7) Thanks [@mridang](https://github.com/mridang)! - Each SDK's root entry now also exports `AuthState` and `UnauthState`, and its `/server` entry exports `AuthResult`, `AuthState`, `UnauthState`, `NextgenSession`, `NextgenMiddlewareOptions` and `ClientAuthResult` beside `getAuth`, so a server route can type what `getAuth` returns without reaching into another entry. This matches `@zitadel/sdk-nuxt` and `@zitadel/sdk-next`.

- [#2040](https://github.com/zitadel/nextgen/pull/2040) [`f156704`](https://github.com/zitadel/nextgen/commit/f156704777bb0970790eade0a1cd0636d5431369) Thanks [@mridang](https://github.com/mridang)! - Refuse any request that carries an `x-nextgen-auth-token` header with a 400 "Bad Request" in all six server SDKs, on every route including ignored routes and the proxy path, instead of removing or overwriting the header. This is a behaviour change for clients: the header is an internal channel that only the SDK sets after verifying a session, so a client that sends it, for example a script that copies headers from a previous response, is now rejected.

- [#2023](https://github.com/zitadel/nextgen/pull/2023) [`c1ec7ca`](https://github.com/zitadel/nextgen/commit/c1ec7cae123e47c5ba5c224625835a3245554314) Thanks [@mridang](https://github.com/mridang)! - The agent skills now share the same sections in every SDK. The Next.js and Nuxt skills call the widget section `Widget props and events` and point to the SDK that documents the props, and the Qwik City, SolidStart, SvelteKit and TanStack Start skills gained that section and say which SDK the widgets come from.

- [#2024](https://github.com/zitadel/nextgen/pull/2024) [`c0c48ce`](https://github.com/zitadel/nextgen/commit/c0c48ce3102fc25d2719eb6d3fa46507757a9e5d) Thanks [@mridang](https://github.com/mridang)! - Every SDK README now has a Requirements section after Installation that lists the peer dependencies the package declares and links the TypeScript floor shared by all SDKs, instead of the Next.js, Nuxt, Qwik City, SolidStart, SvelteKit and TanStack Start READMEs having none and the others restating the reason for the floor.

- Updated dependencies [[`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7), [`17f56de`](https://github.com/zitadel/nextgen/commit/17f56de60ea40128898b6142d93a22c6fc6f2acd), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`2f2b873`](https://github.com/zitadel/nextgen/commit/2f2b87360d8604bf0f82271fb27958fbd29170f3), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`66ad8b6`](https://github.com/zitadel/nextgen/commit/66ad8b6a3b2bc42ea8e4678940b686a15a1555ea), [`40470cc`](https://github.com/zitadel/nextgen/commit/40470ccc49759e091c72e103430df0e035dc1f9e), [`decabad`](https://github.com/zitadel/nextgen/commit/decabad10dcd9fb78e5745a62d1e0a9434bd76c0), [`b4886f9`](https://github.com/zitadel/nextgen/commit/b4886f98de362ef6e80cb5e49a38e97daa2288b0), [`290dfe6`](https://github.com/zitadel/nextgen/commit/290dfe6f1c9b45d592e42703573a6acd5b16fa2a), [`4a4132f`](https://github.com/zitadel/nextgen/commit/4a4132fd2dc13f3a833a7aa0ab1dd35ef9b8fd6b), [`a76143e`](https://github.com/zitadel/nextgen/commit/a76143ef82829d098a30de40542f1c9bffb8eb99), [`cba30e6`](https://github.com/zitadel/nextgen/commit/cba30e6df9d61cf399c9d3f7288d21e97c63dd88), [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7), [`3949dab`](https://github.com/zitadel/nextgen/commit/3949daba71747aa6590ef6d454df482329f3322b), [`7fbd942`](https://github.com/zitadel/nextgen/commit/7fbd942580560ccab74d3fdd19b3e1eb6d922ee7), [`bdfca75`](https://github.com/zitadel/nextgen/commit/bdfca75531cd27245da2056b0d048723be012820), [`4a5578b`](https://github.com/zitadel/nextgen/commit/4a5578bf825132c047f37d124d616a3a4f9e9da9), [`44abdb8`](https://github.com/zitadel/nextgen/commit/44abdb8e827ce34d7aae8d620d43904b3142baf9), [`40c35c8`](https://github.com/zitadel/nextgen/commit/40c35c8f49e4e967ff701cf510b6cc6a4e776fc8), [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7), [`ed703ed`](https://github.com/zitadel/nextgen/commit/ed703eddc7791c0cae0844ae30eba29b631db53f), [`02c751f`](https://github.com/zitadel/nextgen/commit/02c751fc59b542e1c9ac6081875a91aa03bc0cbc), [`9564ecf`](https://github.com/zitadel/nextgen/commit/9564ecf403a6e3383c7bf2215708e897aed1f124), [`c0c48ce`](https://github.com/zitadel/nextgen/commit/c0c48ce3102fc25d2719eb6d3fa46507757a9e5d), [`36fbcb4`](https://github.com/zitadel/nextgen/commit/36fbcb4e5383a0d6764efc44e9ac6da4e5c8d596), [`b3b0b28`](https://github.com/zitadel/nextgen/commit/b3b0b2888f0e64a4805f373a9835d8dc853add84), [`c205f49`](https://github.com/zitadel/nextgen/commit/c205f49fa0c6c0ea44407da6776cdb6e5dcfdfc9), [`13042d8`](https://github.com/zitadel/nextgen/commit/13042d8957738091ac428f28c7191f9b2e912697), [`c095aa3`](https://github.com/zitadel/nextgen/commit/c095aa334f77b5b59b6f72baae22703cd7c5369d), [`8182584`](https://github.com/zitadel/nextgen/commit/8182584001fe2115851022e8f92e696db52ee8be), [`3301e90`](https://github.com/zitadel/nextgen/commit/3301e90778a633b6d900a8ca427944f9e0b996d8)]:
  - @zitadel/sdk-core@1.0.0-alpha.26
  - @zitadel/api@1.0.0-alpha.26
  - @zitadel/components@1.0.0-alpha.26
  - @zitadel/sdk-react@1.0.0-alpha.26
