---
"@zitadel/server": patch
---

The OTLP HTTP exporters (traces, logs, metrics) send an export again, once, on a new connection when the connection they reused has died, instead of dropping the batch. On a host that pauses the server between requests, such as Vercel, the first export after a pause used to fail with a broken pipe. `OTEL_EXPORTER_OTLP_TIMEOUT` and its per-signal variants still bound each export.
