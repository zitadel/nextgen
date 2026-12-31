---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/components": minor
"@zitadel/config": minor
---

A new password can have up to 200 characters instead of 64, and a [password policy](https://preview.zitadel.com/docs/guides/password-policy) can set `max_length` up to 200. A project that hashes passwords with bcrypt takes at most 72 bytes: `<zitadel-login>` shows that maximum, and `zitadel deploy` and `zitadel preview` warn about a policy that allows more.

**Breaking:** A password with few enough characters but too many bytes for bcrypt is refused with `user.password_policy_violation` and a `max_bytes` violation instead of `user.password_too_long`. Handle `max_bytes` where you handle `max_length`.
