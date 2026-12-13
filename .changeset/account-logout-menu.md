---
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-angular": minor
---

The user menu of `<zitadel-logout>` gets a "Manage account" link when the new `profile-url` attribute is set. The link goes to that address only when it is an http or https address, the same check `sign-in-url` uses. The menu texts follow `lang` and `locales`, like the other account elements, and the built-in texts are translated into German and Italian. See https://preview.zitadel.com/docs/sdks/components.
