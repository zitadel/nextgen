---
"@zitadel/sdk-core": minor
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

Every UI SDK now reads who is signed in the same way: `useSession()` in `sdk-react`, `sdk-vue` and `sdk-qwik`, `zitadelSession()` in `sdk-svelte`, `createSession()` in `sdk-solid`, and `injectSession()` in `sdk-angular`. Each returns the session's status, identity, error and `isRefreshing` in its framework's reactive form, with `refresh()`, and shares one server read across the page. The meta-framework SDKs that re-export widgets re-export the same hook and session names. Each SDK also exports `sessionStore()` and the `ZitadelSession*` types.

`@zitadel/sdk-core/session` exports the `BindableStore` type, the part of a resource store that every framework binding subscribes to.

**Breaking:** `@zitadel/sdk-react` no longer exports the one-shot `getSession()`: read the session with `useSession()` in a component or `sessionStore()` outside one. In `sdk-next`, the server read `auth()` is now `getAuth()`, and the browser `getSession()` of `@zitadel/sdk-next/session` is gone: read the session in the browser with `useSession()` or `sessionStore()` from `@zitadel/sdk-next/components`. Unlike the old `getSession()`, they take no project from `NEXT_PUBLIC_ZITADEL_PROJECT_ID`: without `configureZitadel()` or a `projectId`, they report `error`.
