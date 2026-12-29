---
"@zitadel/sdk-core": patch
"@zitadel/sdk-next": patch
"@zitadel/sdk-nuxt": patch
"@zitadel/sdk-sveltekit": patch
"@zitadel/sdk-solid-start": patch
"@zitadel/sdk-tanstack-start": patch
"@zitadel/sdk-qwik-router": patch
"@zitadel/sdk-astro": patch
"@zitadel/sdk-remix": patch
---

`protectedRoutes` covers a page however its path is spelled, so `/Profile` asks for a sign-in like `/profile`. A middleware of your own that calls `matchesRoutes` from `@zitadel/sdk-core` for such routes should call the new `matchesProtectedRoutes`.
