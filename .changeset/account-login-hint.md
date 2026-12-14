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

The new `login-hint` attribute of `<zitadel-login>` pre-fills the identifier field on the first step with a login name, such as the address the visitor signed in with before. It never replaces what the visitor has typed, and nothing is submitted until the visitor continues. A `login_hint` query parameter of the page wins over the attribute. See https://preview.zitadel.com/docs/sdks/components.
