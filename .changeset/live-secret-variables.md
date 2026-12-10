---
"@zitadel/server": minor
---

Secret variables are read live where a request uses them instead of being frozen with the login config version: `setVariables` rotates a client secret at once, and `undoLoginConfig` never brings a replaced secret back. Plain variables stay frozen with the version.
