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

Make an explicit `purpose="login"` win over the `flow_purpose` query parameter of the page, as any other `purpose` does; an unset `purpose` still lets the parameter decide.

**Breaking:** an app that sets `purpose="login"` and relied on the `flow_purpose` query parameter to override it now starts a login flow. Leave `purpose` unset on the page that the parameter should decide.
