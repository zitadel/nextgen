---
"@zitadel/server": patch
---

A password step after a provider sign-in on a sign-up now checks the user's password. Before, a login flow accepted any password there, whether the step followed `sso_authenticated` or a step that creates the user with `create_user_with_sso`.
