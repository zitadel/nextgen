---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person signs out another of their devices with `DELETE /sessions/{session_id}`, on their session cookie or with a token that carries `session.delete`. The session the browser is on is ended with `DELETE /sessions/me` instead, which also clears its cookie, and `GET /users/me/sessions` lists the IDs to revoke. See the [sessions reference](https://preview.zitadel.com/docs/reference/api/sessions).
