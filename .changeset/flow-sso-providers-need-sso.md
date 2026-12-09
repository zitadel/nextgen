---
"@zitadel/server": patch
---

The server refuses a login flow whose step offers `sso_providers` when the user schema it names does not enable `sso`. A flow saved that way before now fails its next release build, until the schema enables `sso` or the step drops `sso_providers`. `zitadel plan` already reported such a flow.
