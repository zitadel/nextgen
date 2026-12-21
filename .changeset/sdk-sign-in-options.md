---
"@zitadel/api": minor
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-astro": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-remix": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-tanstack-start": minor
"@zitadel/sdk-vue": minor
---

Add `accountName`, `flowPurpose` and `teamId` to `signIn()`, to the server `ensureAuthenticated()` of the eight full-stack SDKs, to the `signedIn()` route guards and to `<zitadel-login>` with its wrappers. `accountName` pre-fills the sign-in field, `flowPurpose` opens a screen such as `"register"`, and `teamId` scopes the sign-in to one team. `signIn()` and the guards put them on the login page URL as the `account_name`, `flow_purpose` and `team_id` query parameters, next to `next`; an omitted option adds nothing. A `flowPurpose` that is not a known purpose, and an `accountName` of more than 254 characters or with a control character, are refused with `E_ZITADEL_NAVIGATION_REFUSED` and navigate nowhere; the message never holds the account name. `<zitadel-login>` reads the parameters like `next`, sends them to the flow start as `purpose`, `hint.login_name` and `hint.team_id`, and ignores an invalid value. It gains the `account-name`, `flow-purpose` and `team-id` attributes, which win over the URL; `purpose` keeps working as an alias of `flow-purpose`. The element never submits the account name for the user. The account name is visible in the URL, in logs and in the browser history; it carries no secret and the server never trusts it.
