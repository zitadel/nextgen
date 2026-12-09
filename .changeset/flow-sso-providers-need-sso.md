---
"@zitadel/server": patch
"@zitadel/cli": patch
"@zitadel/config": patch
---

The server refuses a login flow whose step offers `sso_providers` when the user schema it names does not enable `sso`, as `zitadel plan` already did.

**Upgrading from an earlier version:** A flow saved that way before fails its next release build, until the schema enables `sso` or the step drops `sso_providers`. In `@zitadel/config/validate`, `validateFlowDefinition` reports the rule `sso/flow-enables-sso` and `validateProject` no longer does.
