---
"@zitadel/server": minor
---

When the release a sign-in started under sets `mfa_enforced: true` in its `authentication` policy, a passkey sign-in now asks the authenticator to verify the user. It is `required` when the user schema is known, from the login flow or from the identified user, and does not enable `password`. Otherwise it is at least `preferred`, and the response of `createAuthAttemptChallenge` shows the value used.
