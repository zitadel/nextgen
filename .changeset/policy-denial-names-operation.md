---
"@zitadel/server": patch
---

When the password policy refuses a password, the details of the error `user.password_policy_violation` now also name the policy and the operation that evaluated it: `"policy": "password"` and `"operation": "auth.factor.password.set"`, next to `violations`.
