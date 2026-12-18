---
"@zitadel/server": minor
---

Adding a passkey in a [login flow](https://preview.zitadel.com/docs/guides/edit-login-flow) started for a signed-in session now needs a password, passkey or external sign-in completed in that flow; before, the session's earlier sign-in was enough. A flow for a session checks the password against the session's user, and a refused enrollment returns its step with `error.unmet_authentication_requirements`.
