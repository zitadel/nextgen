---
"@zitadel/server": minor
---

Record a `policy.evaluate.denied` event when a project's policy refuses an operation, such as a password that is too short. Set `events.policy.decisions` to `all` to also record admitted operations, or to `none` to record neither.
