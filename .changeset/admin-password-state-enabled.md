---
"@zitadel/server": minor
"@zitadel/api": minor
---

`GET /users/{user_id}/password` (`getUserPasswordState`) always answers `enabled`, which says whether the user's schema turns password sign-in on in the release that serves the project. It answers `409` with a `rel.*` code when that release cannot be read.
