---
"@zitadel/server": minor
"@zitadel/config": minor
"@zitadel/cli": minor
"@zitadel/api": minor
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-tanstack-start": minor
---

Keep a build on its release: set the release ID `zitadel deploy` or `zitadel preview` prints (`preview` now prints the release ID) as the build's release, and `<zitadel-login>` requests it in `X-Zitadel-Release`. `zitadel settings release-retention --keep N` sets how many earlier deployments stay retained; an unserved request gets the release the flow would get without it. See [`createFlow`](https://preview.zitadel.com/docs/reference/api/flows/createFlow).

**Breaking:** `zitadel preview --json` no longer emits `data.release_env`; read the release ID from `data.release_id`.
