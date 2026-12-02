---
"@zitadel/server": minor
"@zitadel/cli": patch
---

Record a `policy.evaluate.denied` event when a project's policy refuses an operation, such as a password that is too short. Set `events.policy.decisions` to `all` to also record the operations a policy admits, or to `none` to record neither. The events are written when the policy decides and can be missing when the database does not answer. The CLI's skill for AI agents says how to find what the password and sign-up policies refused with `event list --filter event_type=policy.evaluate.denied`.
