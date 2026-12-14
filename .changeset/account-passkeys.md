---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person adds a passkey with `POST /users/me/passkeys/registrations` and its finish call, and removes one with `DELETE /users/me/passkeys/{passkey_id}`. Both need a recent sign-in. Removing the last way in answers `409` `user.last_sign_in_method`. Where the schema turns passkey sign-in off, adding answers `403` `user.passkey_disabled`.
