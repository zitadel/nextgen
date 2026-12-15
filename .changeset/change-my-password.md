---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person changes their own password with `PUT /users/me/password`, and a person with none sets a first one. The change signs out their other sessions and, on the platform project, ends their personal access tokens. Reading the password state now depends on the request's `Origin`, and can answer `403` or `409` where it answered `200`.
