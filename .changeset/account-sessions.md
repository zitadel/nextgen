---
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-tanstack-start": minor
---

The new `<zitadel-my-sessions>` element, exported as `ZitadelMySessions` by every UI and framework SDK, lists the places the user is signed in and signs them out. It is the sessions tab of `<zitadel-my-profile>`. Signing out this browser fires `zitadel-signout`; signing out another session fires `zitadel-profile-update` with the section `sessions` and the action `revoke`.
