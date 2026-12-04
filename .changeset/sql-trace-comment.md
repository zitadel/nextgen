---
"@zitadel/server": minor
---

PostgreSQL queries on a sampled request now carry that request's trace in a SQL comment, so Cloud SQL Query Insights and CockroachDB (`sql.sqlcommenter.enabled`) can tie a statement to the trace. A query with arguments then takes one extra round trip and is not reused from the driver statement cache, because each comment is unique. Unsampled requests are unchanged.
