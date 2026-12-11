---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/config": minor
"@zitadel/api": minor
---

`POST /policies` and `zitadel deploy` now accept two more [policies](https://preview.zitadel.com/docs/guides/deploy#policies): `authentication` with the setting `mfa_enabled`, and `factor_enrollment` with `first_enrollment` and `factor_enrollment_link_seconds`. The server stores and pins both policies but does not evaluate them yet, so the settings change no sign-in and no enrollment. The API reference describes the settings as they will be enforced. With `"mfa_enabled": true`, a release is refused unless `factor_enrollment` sets `first_enrollment` and every user schema that enables `password`, `passkey` or `sso` also enables `passkey`. Each login flow of such a schema also has to offer a passkey, which the default login flow does not.
