---
"@zitadel/server": minor
---

When the release a sign-in started under sets `mfa_enforced: true` in its `authentication` policy, a passkey sign-in now asks the authenticator to verify the user. It is `required` when nobody the sign-in could be for has a password: no user schema of the release enables `password`, or the identified user's does not. Otherwise it is at least `preferred`, and the response of `createAuthAttemptChallenge` shows the value used.
