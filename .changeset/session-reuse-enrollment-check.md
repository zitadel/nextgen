---
"@zitadel/server": minor
---

Adding a passkey in an authentication attempt that continues a session now needs a password, passkey or external sign-in completed in that attempt; before, the session's earlier sign-in was enough. The attempt checks the password against the session's user, and a refused enrollment answers `att.unmet_authentication_requirements`.
