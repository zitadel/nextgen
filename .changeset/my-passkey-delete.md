---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person removes one of their passkeys with `DELETE /users/me/passkeys/{passkey_id}` (`deleteMyPasskey`). It needs a sign-in within the last 15 minutes, and the last way to sign in cannot be removed. Removing a passkey ends the person's personal access tokens. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
