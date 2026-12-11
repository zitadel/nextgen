---
"@zitadel/server": patch
---

When the server stops on an error, its `run error` log line now also carries the error's cause. A failed seeding used to log only `failed to commit transaction`; it now names the database error behind it.
