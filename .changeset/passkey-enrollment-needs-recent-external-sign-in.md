---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
---

A user who signed in only at an external provider can now add a passkey in the same sign-in only when the provider's `auth_time` says that they authenticated during it. Otherwise `<zitadel-login>` asks them to sign in with the provider again, with `max_age=0`. See https://preview.zitadel.com/docs/guides/social-sign-in#add-a-passkey-after-a-provider-sign-in.

**Breaking:** a user of a provider that returns no `auth_time` can no longer add a passkey after a provider-only sign-in. The login shows `error.unmet_authentication_requirements`, `verifySignIn` refuses with `att.unmet_authentication_requirements`, and the event `auth.factor.passkey.enrollment_refused` has the reason `external_sign_in_not_recent`.
