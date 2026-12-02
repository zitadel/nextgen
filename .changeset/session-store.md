---
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
---

`sdk-core` gains a session store that shares one read between components, refreshes it, and forgets it when nothing is mounted. `@zitadel/sdk-react` exports `useSession()` on top of it. The other UI SDKs follow in a later release.

**Breaking:** one project now has one store per page, so a second lookup for the same project through a different proxy path throws synchronously instead of creating a second store. During a React render this throws the error into the component tree. Use one consistent proxy path per project, and set it once with `configureZitadel()` where it can.

**Breaking:** the result type of the React hook is renamed from `ZitadelUseSessionResult` to `ZitadelSessionResult`. The `ZitadelClientAuthResult`, `ZitadelClientAuthState` and `ZitadelGetSessionOptions` types are no longer exported from `@zitadel/sdk-react`. `getSession` is still exported from `@zitadel/sdk-react` and unchanged.
