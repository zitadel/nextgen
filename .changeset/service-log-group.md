---
"@zitadel/server": patch
---

Log lines of the server's internal services nest their fields under `svc` instead of `service`, so they keep the top-level `service` every line carries. Before, the `service` group overrode it in JSON output, and a backend that reads `service` as the line's service, such as Datadog, filed those lines under an object.

**Breaking:** log queries on these fields change from `service.*` to `svc.*`, for example `svc.service_name`.
