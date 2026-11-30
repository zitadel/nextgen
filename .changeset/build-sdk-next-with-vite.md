---
"@zitadel/sdk-next": patch
"@zitadel/sdk-core": patch
"@zitadel/sdk-qwik-router": patch
"@zitadel/sdk-solid-start": patch
"@zitadel/sdk-sveltekit": patch
---

`@zitadel/sdk-next` now ships minified JavaScript with source maps, built like the other server SDKs; every `"use client"` module keeps its directive in its own file. `@zitadel/sdk-core`, `@zitadel/sdk-qwik-router`, `@zitadel/sdk-solid-start` and `@zitadel/sdk-sveltekit` now emit one JavaScript file per source file instead of shared chunks. What every package exports is unchanged.
