---
"@zitadel/sdk-angular": patch
"@zitadel/sdk-qwik": patch
"@zitadel/sdk-qwik-router": patch
"@zitadel/sdk-react": patch
"@zitadel/sdk-solid": patch
"@zitadel/sdk-solid-start": patch
"@zitadel/sdk-svelte": patch
"@zitadel/sdk-sveltekit": patch
"@zitadel/sdk-vue": patch
---

The READMEs of the SPA SDKs, `@zitadel/sdk-sveltekit`, `@zitadel/sdk-solid-start` and `@zitadel/sdk-qwik-router` now say how to serve an app under a base path: put the base in front of `postSignInUrl` and `postSignOutUrl`, and for the three server SDKs also set `proxyPath` to the base plus `/__nextgen` in the server settings and in `configureZitadel`, and prefix `protectedRoutes` and `loginPath`.
