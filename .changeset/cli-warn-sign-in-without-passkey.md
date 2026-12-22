---
"@zitadel/cli": minor
"@zitadel/config": patch
---

With `mfa_enforced: true`, `zitadel deploy`, `deploy --dry-run`, `preview`, `release create` and `doctor` now warn about each step that ends a login flow without a passkey action, such as a "skip" button, because a user who has not used a passkey by then is refused once the policy is enforced.
