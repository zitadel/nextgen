---
"@zitadel/server": patch
---

Exchanging a session reads the auth attempt's and the session's verified checks with the records themselves, promotes and prunes checks in one statement, and finalizes the session and its token in one round trip. A new team membership index serves the earliest-membership lookup.
