---
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-tanstack-start": minor
---

`<zitadel-session>` and `<zitadel-logout>` now fire `zitadel-session-error` when loading the session or signing out fails with anything other than the backend's no-session answer. The detail is `{ status?, code?, message, phase }`, with `phase` set to `"load"` or `"signout"`, and the SDKs surface it as an `onSessionError` callback (`onSessionError$` in Qwik), typed as `ZitadelSessionErrorDetail`. A failed load shows its error in the session card; the avatar menu stays hidden.
