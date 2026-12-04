---
"@zitadel/server": minor
---

Sampled PostgreSQL queries now carry the request trace in a SQL comment, so Cloud SQL Query Insights and CockroachDB can tie a statement to the trace. A CockroachDB migration turns on `sql.sqlcommenter.enabled`, which stores the comment as query tags. Each comment differs, so the driver does not reuse a prepared statement. Unsampled requests are unchanged.
