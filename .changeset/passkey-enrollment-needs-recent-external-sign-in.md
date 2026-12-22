---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
---

A user who signed in only at an external provider can now add a passkey in a login flow only when the provider reports, in `auth_time`, that the user authenticated during that sign-in. Otherwise `<zitadel-login>` sends the user to the provider again with `max_age=0`, and shows the passkey step again after the return. See https://preview.zitadel.com/docs/guides/social-sign-in#add-a-passkey-after-a-provider-sign-in.

**Breaking:** a user of a provider that returns no `auth_time`, such as Google, can no longer add a passkey after a provider-only sign-in. The step returns `error.unmet_authentication_requirements`, and the event `auth.factor.passkey.enrollment_refused` has the reason `external_sign_in_not_recent`. `submitFlowStep` accepts `return_target` on any action, and a client that drives flows itself sends it with `passkey_register` to get the `sso-redirect` step.
