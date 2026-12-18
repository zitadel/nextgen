---
"@zitadel/server": patch
---

Listing events filtered by several values runs one query, the project-claim check reads the project and its owning team together, a platform operator's events read skips the second admin check, and `GET /users/me/projects` and `GET /sessions/me` reuse the session lookup's user and token status instead of querying again.
