---
"@zitadel/server": minor
---

The server's line per request now reads like an access log line, its method, path, status and duration (`POST /api/v1/projects 201 12ms`), instead of `request served`. Every log line carries `instrumentation.service_name` as `service` and `instrumentation.service_version` as `version`, telemetry export failures log at `WARN`, and per-read `getting project` lines moved to `DEBUG`.

**Breaking:** log queries on the request line's fields change. They are no longer grouped under `request` and take OpenTelemetry's HTTP names: `http.request.method`, `url.path`, `http.route`, `http.response.status_code` and `http.response.body.size`; `operation_id` and `duration` keep theirs.
