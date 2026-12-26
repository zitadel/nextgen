---
"@zitadel/server": patch
---

Signing in takes fewer database round trips: a new session is created in one statement, and user schema revisions are resolved in one query.
