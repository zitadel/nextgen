---
"@zitadel/server": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-tanstack-start": minor
---

Add `ZitadelSignedIn` and `ZitadelSignedOut` to every framework SDK: show content only while a user is signed in, or only while no user is signed in.

**Breaking:** `@zitadel/sdk-qwik` and `@zitadel/sdk-qwik-router` need Qwik 2.0.0-rc.6 or newer. Upgrade `@qwik.dev/core`, and `@qwik.dev/router` if you use it.
