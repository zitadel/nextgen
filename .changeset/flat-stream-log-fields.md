---
"@zitadel/server": minor
---

The server's log lines keep all their fields at the top level, so Google Cloud Error Reporting now also finds the errors logged by services and by `migrate`.

**Breaking:** Update saved log queries, alerts and dashboards. Fields that were nested under `svc` or `runtime` are now at the top level: `svc.service_name` is `service_name`, and `svc.error` is `error`. The `source` of a "runtime resolved" line is now `resolved_by`.
