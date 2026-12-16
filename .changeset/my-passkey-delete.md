---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person removes one of their passkeys with `DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}` (`deleteMyPasskey`), proven by an auth attempt that verifies another of their passkeys (`auth_attempt_id`) or by a sign-in in the last 15 minutes. Their only passkey cannot be removed (`att.unmet_authentication_requirements`), and the removal ends their other sessions, their sign-ins in progress and their personal access tokens.

An administrator removes a passkey of a user with `DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}` (`deleteUserPasskey`, scope `user.write`). It may be the last passkey. On the platform project it takes a platform admin's own console session, signed in within the last 15 minutes, and a token is refused. The removal ends all of the user's sessions, their sign-ins in progress and their personal access tokens. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
