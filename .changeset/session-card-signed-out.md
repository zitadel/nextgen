---
"@zitadel/components": patch
"@zitadel/sdk-react": patch
"@zitadel/sdk-vue": patch
"@zitadel/sdk-svelte": patch
"@zitadel/sdk-solid": patch
"@zitadel/sdk-qwik": patch
"@zitadel/sdk-angular": patch
"@zitadel/sdk-next": patch
"@zitadel/sdk-nuxt": patch
"@zitadel/sdk-sveltekit": patch
"@zitadel/sdk-solid-start": patch
"@zitadel/sdk-qwik-router": patch
"@zitadel/sdk-tanstack-start": patch
---

`<zitadel-session>` no longer shows "Signed in as" and a sign-out button when nobody is signed in, including after its own sign-out. It shows "You are not signed in." instead, which the new `signed-out` slot replaces.
