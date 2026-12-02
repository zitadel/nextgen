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
---

Every UI SDK adds a user hook for code that only needs who is signed in: `useUser()` in `sdk-react`, `sdk-vue`, `sdk-qwik`, `zitadelUser()` in `sdk-svelte`, `createUser()` in `sdk-solid` and `injectUser()` in `sdk-angular`. It shares the one session read of the page, so a page that uses both the session and user hooks causes one request, and it returns the signed-in user with the same status rules as the session hook. The meta-framework SDKs re-export it, and `sdk-core` exports `userStore()` for the same read. The hooks and the store take no arguments: they read the project that `configureZitadel()` set up in the browser page, the same as the session hook and store.
