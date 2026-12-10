---
"@zitadel/server": minor
"@zitadel/api": minor
---

Secret variables are read live where a request uses them instead of being frozen with the login config version: `setVariables` rotates a client secret at once, and `undoLoginConfig` never brings a replaced secret back. Plain variables stay frozen with the version.

`deleteVariable`, or a `setVariables` that removes a secret, empties it or makes it plain, now answers `409` with `var.in_use` while the live login config names that secret as a client secret. The details list the names and the clients that name them; apply a config without the reference first.
