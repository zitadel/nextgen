---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/config": minor
"@zitadel/api": minor
---

`POST /policies` and `zitadel deploy` now take two more [policies](https://preview.zitadel.com/docs/guides/deploy#policies): `auth.attempt.hand_off` with the setting `mfa`, and `auth.factor.enroll` with `first_enrollment` and `factor_enrollment_link_seconds`. No sign-in or enrollment reads them yet, so their settings have no effect yet. With `"mfa": true`, a release is refused unless `auth.factor.enroll` sets `first_enrollment` and every user schema that enables `password`, `passkey` or `sso` also enables `passkey`.
