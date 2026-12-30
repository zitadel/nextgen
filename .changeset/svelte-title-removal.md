---
"@zitadel/sdk-svelte": patch
"@zitadel/sdk-sveltekit": patch
---

Removing the `title` prop from `ZitadelLogin`, `ZitadelLogout` or `ZitadelSession` in Svelte now removes the attribute from the widget element, instead of leaving `title="null"`.
