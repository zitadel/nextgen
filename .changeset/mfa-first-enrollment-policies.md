---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/config": minor
"@zitadel/api": minor
---

`POST /policies` and `zitadel deploy` now take two more [policies](https://preview.zitadel.com/docs/concepts/policies#releases): `auth.attempt.hand_off` with the setting `mfa`, and `auth.factor.enroll` with `first_enrollment` and `factor_enrollment_link_seconds`. No sign-in or enrollment reads them yet. With `"mfa": true`, a release is refused unless its user schemas and login flows offer a passkey, which the default login flow does not.
