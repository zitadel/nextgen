---
"@zitadel/server": patch
---

The server's line per request now reads like an access log line, its method, path, status and duration (`POST /api/v1/projects 201 12ms`), instead of `request served`; the same values stay fields. Logs carry `instrumentation.service_version` as their `version` when it is set, telemetry export failures log at `WARN`, and per-read `getting project` lines moved to `DEBUG`.
