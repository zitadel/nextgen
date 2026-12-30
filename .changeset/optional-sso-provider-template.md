---
"@zitadel/server": minor
"@zitadel/api": minor
---

A sign-in step now leaves out a provider's `template` when its connection has none, instead of sending an empty string. `<zitadel-login>` still shows such a provider as a text-only button.

**Breaking:** `template` is optional on each entry of a flow step's `sso_providers`. A client that reads it must handle its absence; in the Go client it is an `OptString`.
