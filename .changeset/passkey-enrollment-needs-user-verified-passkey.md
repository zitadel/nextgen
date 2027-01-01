---
"@zitadel/server": minor
"@zitadel/config": patch
---

A user who already has a passkey can now add another one in an authentication attempt only after signing in with a passkey that verified the user in that attempt: a password, an external sign-in or a passkey without user verification is no longer enough. Until then it is refused with `att.unmet_authentication_requirements` and writes the event `auth.factor.passkey.enrollment_refused`. With `mfa_enforced: true`, a passkey registration requires user verification when the user schema does not enable `password`.
