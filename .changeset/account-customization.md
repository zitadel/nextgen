---
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-tanstack-start": minor
---

The `<zitadel-my-*>` elements, `<zitadel-my-profile>`, `<zitadel-session>` and `<zitadel-logout>` can be customized with `::part()` names, `:state()` custom states (such as `loading`, `empty` and `confirming`) and named slots for the heading, the empty and signed-out messages and extra actions. `<zitadel-my-profile>` re-exports the parts of the tab it draws. The `ZitadelSession` and `ZitadelLogout` components of the SDKs pass their children to these slots.
