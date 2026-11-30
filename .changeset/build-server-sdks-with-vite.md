---
"@zitadel/sdk-core": patch
"@zitadel/sdk-nuxt": patch
"@zitadel/sdk-qwik-router": patch
"@zitadel/sdk-solid-start": patch
"@zitadel/sdk-sveltekit": patch
"@zitadel/sdk-tanstack-start": patch
---

`@zitadel/sdk-core`, `@zitadel/sdk-qwik-router`, `@zitadel/sdk-solid-start`, `@zitadel/sdk-sveltekit` and `@zitadel/sdk-tanstack-start` now ship minified JavaScript with source maps and one type declaration file per source file. `@zitadel/sdk-nuxt` now ships its Nuxt runtime as one file per source file with its declarations, plus a `module.json`, the layout Nuxt's own module builder produces. What they export is unchanged, except that `@zitadel/sdk-core/types` no longer declares three internal names (`NATIVE_NAMES`, `STANDARD_NAMES`, `NativeName`) that never existed at runtime.
