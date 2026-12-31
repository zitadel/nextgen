---
"@zitadel/server": patch
---

The server now deletes the IP address and browser stored with a session when the session ends, and authorization requests, refresh grants and personal access tokens a day after they expire. A background job that crashes or hangs no longer stops the other jobs or the server, and every failed job is logged as an error.
