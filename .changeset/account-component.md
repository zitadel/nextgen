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

The new `<zitadel-my-profile>` page, exported as `ZitadelMyProfile` by every UI and framework SDK, shows the account area of the signed-in user. Its tabs are the `<zitadel-my-*>` sections nested in it, or the built-in tabs when none are nested. The open tab stays in the URL hash, so a reload opens it again. The path and query are kept, and a hash that names no tab, such as the route of a hash-router app, is left alone, so a reload on such an app opens the first tab. See https://preview.zitadel.com/docs/sdks/my-profile.
