---
"@zitadel/sdk-core": patch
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

The read hooks reread the session when the page fires `zitadel-profile-update`, as they already do on `zitadel-signout`, so a saved change in a `<zitadel-my-*>` section shows without a reload. See https://preview.zitadel.com/docs/sdks/my-profile.
