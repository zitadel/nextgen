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

The new `<zitadel-my-details>` element, exported as `ZitadelMyDetails` by every UI and framework SDK, shows the signed-in user's own details, with inputs that follow the properties of their user schema. It is the details tab of `<zitadel-my-profile>`. A saved change fires `zitadel-profile-update` with the section `details`, forwarded as `onProfileUpdate`. The read hooks also reread the session on `zitadel-profile-update`, so a saved change shows without a reload.
