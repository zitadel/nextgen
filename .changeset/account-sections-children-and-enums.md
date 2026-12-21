---
"@zitadel/components": patch
"@zitadel/sdk-qwik": patch
"@zitadel/sdk-qwik-router": patch
"@zitadel/sdk-solid": patch
"@zitadel/sdk-solid-start": patch
"@zitadel/sdk-svelte": patch
"@zitadel/sdk-sveltekit": patch
---

The Qwik, Solid and Svelte account section wrappers pass their children to the element's slots, and their prop types accept children. A nullable choice in the profile no longer lists `null` as a value, and an embedded account tab no longer writes an empty `lang` attribute.
