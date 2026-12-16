---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person removes one of their passkeys with `DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}` (`deleteMyPasskey`), with a sign-in in the last 15 minutes. The last way to sign in cannot be removed, and under `mfa_enabled` neither can the last passkey, even for a person with a password or a linked account (`user.last_sign_in_method`, with `details.details.reason`). Removing a passkey ends the person's personal access tokens but signs no device out. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
