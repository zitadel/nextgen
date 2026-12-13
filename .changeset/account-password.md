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

The new `<zitadel-my-password>` element, exported as `ZitadelMyPassword` by every UI and framework SDK, changes the password of the signed-in user once the visitor gives the current one, types the new password twice and confirms the change, or sets a first password when the user has none. It is the password tab of `<zitadel-my-profile>`, which hides that tab while password sign-in is off for the user. A successful change fires `zitadel-profile-update` with the section `password` and the action `change`.
