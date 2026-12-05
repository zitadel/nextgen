---
"@zitadel/server": patch
---

Database query spans now carry `peer.service=zitadel.db`, so tracing backends such as Datadog draw the server's connection to its database instead of showing no database dependency.
