---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person unlinks a provider account with `DELETE /users/me/identity_links/{identity_link_id}` (`deleteMyIdentityLink`). It needs a sign-in within the last 15 minutes, and the last way to sign in cannot be removed. Unlinking ends the person's personal access tokens. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
