---
"@zitadel/components": patch
"@zitadel/sdk-core": patch
"@zitadel/sdk-angular": patch
"@zitadel/sdk-qwik": patch
"@zitadel/sdk-react": patch
"@zitadel/sdk-remix": patch
"@zitadel/sdk-solid": patch
"@zitadel/sdk-svelte": patch
"@zitadel/sdk-vue": patch
---

Make an explicit `purpose="login"` win over the `flow_purpose` query parameter of the page, as any other `purpose` does; an unset `purpose` still lets the parameter decide.
