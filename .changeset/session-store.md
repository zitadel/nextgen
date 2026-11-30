---
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
---

`sdk-core` gains a generic resource store that shares one read between components, refreshes it, and forgets it when nothing is mounted. The session store is built on it, and `@zitadel/sdk-react` exports `useSession()` on top of the session store. The other UI SDKs follow in a later release.

**Breaking:** the result type of the React hook is renamed from `ZitadelUseSessionResult` to `ZitadelSessionResult`. The `ZitadelClientAuthResult`, `ZitadelClientAuthState` and `ZitadelGetSessionOptions` types are no longer exported from `@zitadel/sdk-react`.
