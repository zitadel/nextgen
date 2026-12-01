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

Pin a build to the release it was built against: set the release id `zitadel deploy` or `zitadel preview` prints as the build's release, and `<zitadel-login>` sends it as `X-Zitadel-Release`. `zitadel settings pinning --keep N` sets how many earlier deployments stay reachable; any other pin gets the newest. See [Pin your app to a release](https://preview.zitadel.com/docs/guides/pin-a-release).

**Breaking:** `zitadel preview` now prints the release id, not the content hash, and `zitadel preview --json` no longer emits `data.release_env`; read the release id from `data.release_id`.
