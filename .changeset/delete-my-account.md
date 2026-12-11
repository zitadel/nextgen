---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
---

A signed-in person can now delete their own account with `DELETE /users/me` (`deleteMyUser`). It takes the session cookie only, needs a sign-in within the last 15 minutes made since the current password was set (`403` `user.sign_in_required` otherwise), refuses the only owner of a project (`409` `proj.last_owner`) and clears the session cookie.

`<zitadel-account>` has a new Delete account section, last in the navigation, that asks first. Once the account is deleted the element shows as signed out and fires `zitadel-signout`.
