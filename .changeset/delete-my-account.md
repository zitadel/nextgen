---
"@zitadel/server": minor
"@zitadel/api": minor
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

A signed-in person can delete their own account with `DELETE /users/me` (`deleteMyUser`), after a sign-in within the last 15 minutes. The new `<zitadel-my-deletion>` element, exported as `ZitadelMyDeletion`, asks the visitor to type "Delete account" first, then deletes the account and signs them out. See https://preview.zitadel.com/docs/reference/api/users.
