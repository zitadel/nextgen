---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person deletes their own account with `DELETE /users/me` (`deleteMyUser`), and the response clears the session cookie. It needs a sign-in within the last 15 minutes, and the only owner of a project cannot delete themselves until someone else is made an owner. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
