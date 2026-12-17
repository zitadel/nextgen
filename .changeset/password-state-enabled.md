---
"@zitadel/server": minor
"@zitadel/api": minor
---

The password state a person reads (`getMyPasswordState`) and an administrator reads (`getUserPasswordState`) answers `enabled`, which says whether password sign-in is on for the user in the project's live configuration. A UI hides its password section when it is `false`. It reads `true` when nothing live decides it: the project has no live configuration yet, or the live configuration does not cover the user's schema.
