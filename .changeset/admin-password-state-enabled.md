---
"@zitadel/server": minor
"@zitadel/api": minor
---

`GET /users/{user_id}/password` (`getUserPasswordState`) always answers `enabled`, which says whether the user's schema turns password sign-in on in the project's newest primary deployment. It is `true` when the project has no primary deployment or its release was revoked. Both password-state reads, this one and `GET /projects/{project_id}/users/me/password`, can also answer `404` with `proj.not_found` or `rel.not_found`.
