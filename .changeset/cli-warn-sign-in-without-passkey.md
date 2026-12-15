---
"@zitadel/cli": minor
"@zitadel/config": patch
---

With `mfa_enabled: true`, `zitadel deploy`, `deploy --dry-run`, `preview`, `release create` and `doctor` now warn about each login flow route that lets a user finish without a passkey, such as a "skip" button, because that user is refused once the policy is enforced.
