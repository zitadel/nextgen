---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person changes their password with `PUT /users/me/password`, or sets a first one ([guide](https://preview.zitadel.com/docs/guides/password-policy)). The change signs out their other sessions and, on the platform project, ends their personal access tokens. `GET /users/me/password` now answers `enabled`: whether password sign-in is on.

**Breaking:** `GET /users/me/password` now reads the deployment that the request's `Origin` selects. It can answer `403` (`proj.origin_not_allowed`, `proj.preview_not_live`) or `409` (`rel.not_deployed`, `rel.revoked`) where it answered `200`. Call it from an origin that the project allows and has a release deployed to, and handle these errors. Both password-state reads, this one and `GET /users/{user_id}/password`, can also answer `404` with `proj.not_found` or `rel.not_found`.
