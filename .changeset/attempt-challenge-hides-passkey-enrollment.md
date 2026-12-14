---
"@zitadel/server": patch
---

`POST /auth_attempts/{attempt_id}/challenges` and `POST /auth_attempts/{attempt_id}/challenges/{challenge_id}/verify` now answer `404 att.not_found` when the attempt ID is the `registration_id` of a passkey enrollment. A `registration_id` is only for finishing the enrollment on `POST /users/{user_id}/passkeys/registrations/{registration_id}`.
