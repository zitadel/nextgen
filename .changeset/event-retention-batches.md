---
"@zitadel/server": patch
---

The purge of events past their retention deletes in batches, so one that runs out of time keeps what it deleted and the next goes on from there.
