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

The new `<zitadel-my-accounts>` element, exported as `ZitadelMyAccounts` by every UI and framework SDK, lists the identity provider accounts the signed-in user has linked, titled with the provider's name and showing the email the provider reported, and unlinks one after a confirmation that names the provider. It is the accounts tab of `<zitadel-my-profile>`. An unlink fires `zitadel-profile-update` with the section `accounts` and the action `unlink`.
