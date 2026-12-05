---
"@zitadel/server": minor
---

**Breaking:** the server no longer runs on Google Cloud Spanner. `database.spanner` and `NEXTGEN_DATABASE_SPANNER` are gone, so configure `database.postgres` or `database.sqlite` instead; a configuration that still names Spanner fails to start. The `db.system.name` metric attribute no longer takes `gcp.spanner`.
