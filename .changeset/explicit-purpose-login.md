---
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-remix": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-vue": minor
---

Make an explicit `purpose="login"` win over the `flow_purpose` query parameter of the page, as any other `purpose` does; an unset `purpose` still lets the parameter decide, so an app that set `purpose="login"` and relied on the parameter to override it must now leave `purpose` unset.
