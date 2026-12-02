---
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
---

`sdk-core` gains a session store that shares one read between components, refreshes it, and forgets it when nothing is mounted. `@zitadel/sdk-react` exports `useSession()` on top of it. The other UI SDKs follow in a later release.

**Breaking:** there is one session store per page, and it reads the project that `configureZitadel()` set up. `sessionStore()` and `useSession()` take no options, so the project is no longer passed per call, and `ZitadelSessionStoreOptions` is removed. Set the project and proxy path once with `configureZitadel()`.

**Breaking:** the result type of the React hook is renamed from `ZitadelUseSessionResult` to `ZitadelSessionResult`. The `ZitadelClientAuthResult`, `ZitadelClientAuthState`, `ZitadelGetSessionOptions` and `ZitadelSessionStoreOptions` types are no longer exported from `@zitadel/sdk-react`. `getSession` is still exported from `@zitadel/sdk-react` and unchanged.
