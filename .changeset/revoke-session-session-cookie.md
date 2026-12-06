---
"@zitadel/server": minor
"@zitadel/api": minor
---

A person signs out another of their devices with `DELETE /sessions/{session_id}` on their session cookie, as well as with a token that carries `session.delete`. The cookie of one session revokes any other session of the same user and leaves its own alone; a session of another user is refused. `GET /users/me/sessions` lists the session ids to revoke. The operation's description now says that a session that does not exist answers `404` `sess.not_found`, not `204`.
