---
"@zitadel/server": patch
---

A password step after a provider sign-in on a sign-up now checks the user's password. Before, a login flow that routed `sso_authenticated` from its register step to a password step accepted any password there.
