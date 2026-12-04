---
"@zitadel/server": patch
---

When the password policy refuses a password, the details of the error `user.password_policy_violation` now also say which policy refused it: `"operation": "auth.factor.password.set"`, next to `violations`.
