---
"@zitadel/server": minor
"@zitadel/api": minor
---

`GET /users/{user_id}/password` (`getUserPasswordState`) always answers `enabled`, which says whether the user's schema turns password sign-in on in the project's newest primary deployment. It is `true` when the project has no primary deployment or its release was revoked.
