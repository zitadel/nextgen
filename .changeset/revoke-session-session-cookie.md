---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person can sign out another of their devices with `DELETE /sessions/{session_id}` on their session cookie. `GET /users/me/sessions` lists the IDs, and the session the browser is on is still ended with `DELETE /sessions/me`, which also clears the cookie. An admin of a project can end the sessions of its users the same way.
