---
"@zitadel/components": minor
"@zitadel/server": minor
---

Add `<zl-code>`, the box for a one-time code with a resend link that counts down, and show it in `<zitadel-login>` on every step whose challenge is an email code or an authenticator app code; the code travels as the action's `challenge_response` and is never broadcast. A password reset now answers after the same time whether the address has an account or not, sends its mail apart from the request, and gives no password to a user who signs in only with passkeys (`error.recovery_required`).
