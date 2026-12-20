---
"@zitadel/sdk-core": patch
"@zitadel/sdk-next": patch
"@zitadel/sdk-nuxt": patch
"@zitadel/sdk-qwik": patch
"@zitadel/sdk-qwik-router": patch
"@zitadel/sdk-react": patch
"@zitadel/sdk-solid": patch
"@zitadel/sdk-solid-start": patch
"@zitadel/sdk-sveltekit": patch
"@zitadel/sdk-tanstack-start": patch
"@zitadel/sdk-vue": patch
---

Adds a `default` condition to every `exports` entry that listed only `import`, so `next build --webpack` and other bundlers that do not set the `import` condition resolve the SDKs, for example `@zitadel/sdk-next/components`, instead of failing with "Package path is not exported".
