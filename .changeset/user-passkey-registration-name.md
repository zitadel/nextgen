---
"@zitadel/server": minor
"@zitadel/api": minor
---

Finishing a passkey registration for a user with `POST /users/{user_id}/passkeys/registrations/{registration_id}` (`completeUserPasskeyRegistration`) now checks the passkey name the same way as renaming a passkey. A name that is blank or longer than 64 characters is refused with `400 req.invalid`, and the passkey is not stored.

**Breaking:** a caller that sent a blank or over-long `name` to `completeUserPasskeyRegistration` now gets `400 req.invalid`. Send a name of 1 to 64 characters, or leave `name` out so a name is derived from the credential.
