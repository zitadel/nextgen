---
"@zitadel/server": patch
"@zitadel/cli": patch
"@zitadel/config": minor
---

The server refuses a login flow whose step offers `sso_providers` when the user schema it names does not enable `sso`, as `zitadel plan` already did.

**Breaking:** In `@zitadel/config/validate`, `validateProject` no longer reports `sso/flow-enables-sso`; `validateFlowDefinition` does. Run `validateFlowDefinition` on each flow to keep the check. The id moves from `ProjectRuleId` to `FlowRuleId`.

**Upgrading from an earlier version:** A flow saved that way before fails its next release build, until the schema enables `sso` or the step drops `sso_providers`.
