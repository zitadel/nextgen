---
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-remix": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-tanstack-start": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-astro": minor
"@zitadel/server": patch
---

Add `onSignedIn(callback)` and `onSignedOut(callback)` to every SDK. They are plain functions that call your code when the user signs in or out while the page is open, once per change, and return the function that stops listening. They are not called for a page that loads already signed in or signed out. See [Signing in and signing out](https://preview.zitadel.com/docs/sdks/hooks#signing-in-and-signing-out).
