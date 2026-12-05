---
"@zitadel/server": patch
"@zitadel/console": patch
---

On a database with super regions, projects and `GET /regions` carry `residency`: the super region the data stays in, as a customer picks it, by default its name in upper case (`EU`, `US`), or the label `ZITADEL_CRDB_RESIDENCY_LABELS` gives it (`eu=Europe (EU + UK),us=United States`). The console's project list shows it in place of the database region, which shows on hover, and a project's header shows both.
