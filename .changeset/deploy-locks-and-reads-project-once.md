---
"@zitadel/server": patch
---

On SQLite, a primary deploy that takes the project's current primary origins reads the project in one database round trip instead of two. Postgres still locks first and reads after the lock, so a deploy that waited for an origin change sees the origins that change committed.
