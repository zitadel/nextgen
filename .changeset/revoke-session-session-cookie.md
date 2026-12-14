---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person signs out another of their devices with `DELETE /sessions/{session_id}`, on their session cookie or with a token that carries `session.delete`. A session cannot revoke itself with it, and `GET /users/me/sessions` lists the IDs to revoke. See the [sessions reference](https://preview.zitadel.com/docs/reference/api/sessions).
