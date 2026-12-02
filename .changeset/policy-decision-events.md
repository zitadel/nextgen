---
"@zitadel/server": minor
---

Record a `policy.evaluate.denied` event when a project's policy refuses an operation, such as a password that is too short. Set `events.policy.decisions` to `all` to also record the operations a policy admits, or to `none` to record neither. The events are written when the policy decides and can be missing when the database does not answer.
