---
"@zitadel/server": minor
"@zitadel/api": minor
---

The new `PATCH /users/me/passkeys/{passkey_id}` (`updateMyPasskey`) lets a signed-in person rename one of their own passkeys on their session cookie. The request carries `name`, from 1 to 64 characters, and answers `204` when the passkey is renamed. A passkey that does not exist, or belongs to another person, answers `404` `user.passkey_not_found` and changes nothing. No recent sign-in is required. A rename emits the new `auth.factor.passkey.renamed` event, which carries the passkey's ID and never its name. The passkey list (`GET /users/me/passkeys`) also carries `last_used_at`, the time the passkey last signed the person in, which is absent when it has never been used.
