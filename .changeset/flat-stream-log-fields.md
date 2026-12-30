---
"@zitadel/server": patch
---

The server's log lines keep all their fields at the top level. Fields of service log lines were nested under `svc`, and those of `migrate` under `runtime`, so an error logged there was not reported to Google Cloud Error Reporting. A log query on `svc.service_name` now reads `service_name`, and the `source` of a "runtime resolved" line is now `resolved_by`.
