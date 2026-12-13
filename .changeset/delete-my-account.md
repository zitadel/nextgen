---
"@zitadel/server": minor
"@zitadel/api": minor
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

A signed-in person can now delete their own account with `DELETE /users/me` (`deleteMyUser`). It takes the session cookie only, needs a sign-in within the last 15 minutes made since the current password was set (`403` `user.sign_in_required` otherwise), refuses the only owner of a project (`409` `proj.last_owner`) and clears the session cookie.

The new `<zitadel-my-deletion>` element, exported as `ZitadelMyDeletion` by every UI and framework SDK, asks first and then deletes the signed-in user's account. The visitor must type "Delete account" (translated per locale, ignoring surrounding spaces and letter case) before the confirming button works. It is the deletion tab of `<zitadel-my-profile>`. A deletion that needs a recent sign-in shows the "Sign in again" link to the `sign-in-url` page. A deletion fires `zitadel-profile-update` with the section `deletion` and the action `delete`, then `zitadel-signout`, and the element shows as signed out.
