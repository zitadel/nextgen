---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person changes their own password with `PUT /users/me/password`, and a person with none sets a first one. The change signs out their other sessions and, on the platform project, ends their personal access tokens.

**Breaking:** `GET /users/me/password` now reads the deployment that the request's `Origin` selects. It can answer `403` (`proj.origin_not_allowed`, `proj.preview_not_live`) or `409` (`rel.not_deployed`, `rel.revoked`) where it answered `200`. Call it from an origin that the project allows and has a release deployed to, and handle these errors.
