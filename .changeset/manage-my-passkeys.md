---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
---

A signed-in person can now add and remove their own passkeys. `POST /users/me/passkeys/registrations` (`createMyPasskeyRegistration`) and `POST /users/me/passkeys/registrations/{registration_id}` (`completeMyPasskeyRegistration`) register one for the relying party of the request's `Origin`, and `DELETE /users/me/passkeys/{passkey_id}` (`deleteMyPasskey`) removes one. All three take the session cookie only and need a sign-in within the last 15 minutes, made since the current password was set; otherwise they answer `403` `user.sign_in_required`. The only way a person can sign in cannot be removed (`409` `user.last_sign_in_method`). Removing a passkey ends the person's personal access tokens (`auth.token.revoked` with the new reason `passkey_removed`) and emits the new `auth.factor.passkey.removed`.

`<zitadel-account>` has a new Passkeys section that lists them, adds one with the browser's passkey prompt, and removes one after asking.
