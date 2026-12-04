---
"@zitadel/server": minor
---

PostgreSQL queries on a sampled request now carry that request's trace in a SQL comment, so Cloud SQL Query Insights and CockroachDB (`sql.sqlcommenter.enabled`) can tie a statement to the trace. The comment is different for every query, so the driver does not reuse a prepared statement for it. Unsampled requests are unchanged.
