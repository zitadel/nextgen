---
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
---

`sdk-core` gains a session store that shares one read between components, refreshes it, and forgets it when nothing is mounted. `@zitadel/sdk-react` exports `useSession()` on top of it. The other UI SDKs follow in a later release.

**Breaking:** the result type of the React hook is renamed from `ZitadelUseSessionResult` to `ZitadelSessionResult`. The `ZitadelClientAuthResult`, `ZitadelClientAuthState` and `ZitadelGetSessionOptions` types are no longer exported from `@zitadel/sdk-react`, and the `getSession` function is no longer exported from `@zitadel/sdk-react`.
