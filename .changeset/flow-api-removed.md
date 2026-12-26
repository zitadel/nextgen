---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/config": minor
---

A project no longer stores login flows. What a sign-in needs follows from the user schema, the policies and the connections of its release, and the sign-in calls answer it one action at a time.

**Breaking:** these operations are gone: `createFlow`, `getFlowStep`, `submitFlowStep`, `publishFlowDefinition`, `getFlowDefinition` and `listFlowDefinitions`, and with them the permissions `flow_definition.*` and the MCP tool set `flow_definitions`. Call `createSignIn`, `verifySignIn` and `createSignUp` instead. A release bundle with `flow_definitions` is refused, also from the Terraform provider, whose `zitadel_release` lost that attribute. The error codes `flow.proof_invalid` and `flow.rate_limited` are now `sign_up.*`, `flow.auth_request_invalid` and `flow.consent_scopes_invalid` are `sign_in.*`, and every other `flow.*` and `flowdef.*` code is gone. Events lose the field and filter `flow_id`, because the `correlation_id` names the sign-in, and `sign_up.challenge.issued` and `.consumed` replace `flow.signup_challenge.*`. The metric `zitadel.flow.step.transitions` is gone.

**Breaking:** `@zitadel/config` no longer exports `./validate` and `./defaults/default-login.json`, nor `getDefaultLoginFlow`, `SETUP_PRESETS`, `flowConfigSchema`, `normalizeFlowBody` and the other names for flows.

**Upgrading from an earlier version:** releases that hold a login flow stay readable and keep serving; the server ignores the flow. A project that kept sign-up closed by leaving it out of its flow needs `"open": false` in its `sign_up` policy, because sign-up is open without it. The server setting `schema.lru_cache_size` is gone, and the server ignores one that is left in a config file.
