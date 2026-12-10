---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/config": minor
---

A flow step can ask for a code: an action of kind `email_code` mails a six-digit code (10 minutes, 5 tries, a new one after 30 seconds) as the flow enters the step, and verifies the user's email when entered; an action of kind `totp` asks for the code of the user's authenticator app. Both carry `challenge.method` `email_code` or `totp`, and the client submits `{"code": "123456"}` as the proof. A `recovery` flow resets a forgotten password: its `email_code` is a recovery check sent only to a verified email, an unknown address shows the same step and mails nothing, a user with an authenticator app is routed by `totp_required`, and the new `set_password` on_success sets the password once those checks passed and signs the user in. New step errors: `error.code_invalid`, `error.code_expired`, `error.totp_required`, `error.recovery_required`.
