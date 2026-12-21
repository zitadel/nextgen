---
"@zitadel/server": minor
"@zitadel/components": minor
"@zitadel/testing": patch
---

After a completed check on a login step, adapt the credential chooser to the factors the user has enrolled: hide password or passkey when unused, auto-prompt passkey-only accounts, and auto-redirect IdP-only accounts. Identifier-only visits stay uniform (ADR 097). `loginWithPasskey` skips the click while loading and swallows click errors so journey polls do not race the auto action.
