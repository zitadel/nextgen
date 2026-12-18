---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person registers a new passkey in two steps: `POST /users/me/passkeys/registrations` (`createMyPasskeyRegistration`) returns the options for `navigator.credentials.create()`, and `POST /users/me/passkeys/registrations/{registration_id}` (`completeMyPasskeyRegistration`) stores the passkey. It needs a sign-in within the last 15 minutes, and the request must carry an `Origin` the project admits. See the [users reference](https://preview.zitadel.com/docs/reference/api/users).
