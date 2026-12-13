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

The new `<zitadel-my-apps>` element, exported as `ZitadelMyApps` by every UI and framework SDK, lists the apps the signed-in user consented to, named by client name or host, with each granted scope worded as on the consent step, and revokes one app or all of them after a confirmation. It is the apps tab of `<zitadel-my-profile>`. A revoke fires `zitadel-profile-update` with the section `apps` and the action `revoke`.
