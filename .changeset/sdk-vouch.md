---
"@zitadel/sdk-core": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-tanstack-start": minor
"@zitadel/sdk-qwik-router": minor
---

The server SDKs' sign-in proxy can vouch for the app's signed-in user: pass a `vouch` function and the vouching client's `clientId` and `clientSecret` (defaults `ZITADEL_CLIENT_ID`, `ZITADEL_CLIENT_SECRET`), or answer the `zitadel:vouch` Nitro hook with the Nuxt module, and a person already signed in to the app is not asked to sign in again ([guide](https://preview.zitadel.com/docs/guides/existing-users#vouch-from-your-server)).
