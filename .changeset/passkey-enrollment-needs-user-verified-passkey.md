---
"@zitadel/server": minor
"@zitadel/config": patch
---

A user who already has a passkey can now add another one in a [login flow](https://preview.zitadel.com/docs/guides/edit-login-flow) only after signing in with a passkey that verified the user in that flow: a password, an external sign-in or a passkey without user verification is no longer enough. Until then the step does not offer `passkey_register`, and submitting it anyway returns the step with `error.unmet_authentication_requirements` and writes the event `auth.factor.passkey.enrollment_refused`. With `mfa_enforced: true`, a passkey registration requires user verification when the user schema does not enable `password`.
