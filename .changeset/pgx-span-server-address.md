---
"@zitadel/server": minor
---

Database query spans now carry `server.address` and `server.port` of the Postgres host, so tracing backends can tell apart databases of the same name on different clusters.
