---
"@zitadel/sdk-core": minor
"@zitadel/sdk-astro": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-remix": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-tanstack-start": minor
---

The server middleware takes a `signInOptions` option with `accountName`, `flowPurpose` and `teamId`, and puts them on the login page of the `protectedRoutes` redirect, the same URL `ensureAuthenticated()` builds. A value that is not acceptable refuses the redirect with `E_ZITADEL_NAVIGATION_REFUSED`.
