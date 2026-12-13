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

The new `<zitadel-my-profile>` page, exported as `ZitadelMyProfile` by every UI and framework SDK, shows the signed-in user's account area. Its tabs are the `<zitadel-my-*>` sections nested inside it, in written order, each embedded in the page with the page's project settings unless it sets its own, and the framework SDKs pass those children through. With no nested section it shows the registry's tabs. It fires `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` (forwarded as `onSignout`, `onSessionError` and `onProfileUpdate`). It takes `lang` and `locales`. The open tab is kept in the URL hash (`#<tab id>`), so a reload or a link opens it again. The account page stays anchored at the top when you change tabs, keeps a passkey row's buttons together, and draws no divider under the last row of a list. See https://preview.zitadel.com/docs/sdks/my-profile.
