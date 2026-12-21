---
"@zitadel/server": minor
"@zitadel/api": minor
---

The password state a person reads (`getMyPasswordState`) and an administrator reads (`getUserPasswordState`) answers `enabled`, which says whether password sign-in is on, as the project's newest primary deployment turns it on. A UI hides its password section when it is `false`. A project with no primary deployment, or whose newest primary deployment has a revoked or missing release, reads it as `true`.
