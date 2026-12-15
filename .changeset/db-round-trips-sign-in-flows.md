---
"@zitadel/server": patch
---

Starting and submitting a sign-in flow takes fewer database round trips: a new session is created in one statement, a flow submission reuses the auth attempt it already loaded, and user schema revisions are resolved in one query.
