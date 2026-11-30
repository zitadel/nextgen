---
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-tanstack-start": minor
"@zitadel/cli": patch
---

Every UI SDK now reads who is signed in the same way: `useSession()` in `sdk-react`, `sdk-vue` and `sdk-qwik`, `zitadelSession()` in `sdk-svelte`, `createSession()` in `sdk-solid`, and `injectSession()` in `sdk-angular`. Each returns the session's status, identity, error and `isRefreshing` in its framework's reactive form, with `refresh()`, and shares one server read across the page. The meta-framework SDKs that re-export widgets re-export the same hook and session names. Each SDK also exports `getSession()`, `sessionStore()` and the `ZitadelSession*` types.

**Breaking:** the result type of the React hook is renamed from `ZitadelUseSessionResult` to `ZitadelSessionResult`, the name every SDK now uses. The `ZitadelClientAuthResult`, `ZitadelClientAuthState` and `ZitadelGetSessionOptions` types are no longer exported from `@zitadel/sdk-react`.
