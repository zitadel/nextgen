---
"@zitadel/server": minor
"@zitadel/api": minor
---

A person signs out another of their devices with `DELETE /sessions/{session_id}` on their session cookie, as well as with a token that carries `session.delete`. The cookie of one session revokes any other session of the same user and leaves its own alone; a session that does not exist or belongs to another user answers `404` `sess.not_found`. `GET /users/me/sessions` lists the session ids to revoke. A project secret or an operator still gets `204` for a session that does not exist.
