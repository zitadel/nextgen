---
"@zitadel/server": patch
"@zitadel/components": patch
---

Passkey enrollment for an existing user in a login flow now requires a completed sign-in check in the same flow. `<zitadel-login>` shows a message when the enrollment is refused.
