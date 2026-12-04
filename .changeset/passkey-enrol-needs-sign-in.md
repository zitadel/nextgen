---
"@zitadel/server": patch
---

A login flow that offers passkey registration right after the identifier step no longer lets someone who knows an account's login name add their own passkey to it and sign in: adding a passkey to an existing user now takes a password, passkey or SSO sign-in first and is otherwise refused with `400 att.invalid_request`.
