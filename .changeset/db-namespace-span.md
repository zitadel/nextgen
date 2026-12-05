---
"@zitadel/server": patch
---

Database query spans carry `db.namespace`, the database the server connects to, in place of `peer.service=zitadel.db`. Tracing backends such as Datadog infer the database from it as a datastore, so a catalog entry for that datastore receives the server's queries.
