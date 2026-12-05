---
"@zitadel/server": patch
---

Database query spans carry `db.namespace`, the database the server connects to, so tracing backends such as Datadog infer the database as a datastore and a catalog entry for it receives the server's queries.
