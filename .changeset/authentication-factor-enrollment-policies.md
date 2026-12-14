---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/config": minor
"@zitadel/api": minor
---

`POST /policies` and `zitadel deploy` now accept two more [policies](https://preview.zitadel.com/docs/guides/deploy#policies): `authentication` with the setting `mfa_enabled`, and `factor_enrollment` with `first_enrollment` and `factor_enrollment_link_seconds`. The server stores and pins both policies, but no sign-in and no enrollment evaluates them yet, so the settings change neither. `POST /policies/evaluate` and `zitadel policy test` accept the `authentication` policy: a request or a case in `.zitadel/policies/authentication.test.json` names an `operation` and states the completed checks in `facts.completed_factors`, and with `"mfa_enabled": true` it is refused with the violation `mfa` unless the checks prove two factor types. The API reference describes the settings as they will be enforced. With `"mfa_enabled": true`, a release is refused unless `factor_enrollment` sets `first_enrollment` and every user schema that enables `password`, `passkey` or `sso` also enables `passkey`. Each login flow of such a schema also has to offer a passkey, which the default login flow does not.
