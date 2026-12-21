---
"@zitadel/server": minor
---

With `instrumentation.metric.exporter.type` set to `prometheus`, or to `auto` with `OTEL_METRICS_EXPORTER=prometheus`, the server serves its metrics at `GET /metrics` on the main address. Any other exporter type answers 404 there. A server on `auto` with `OTEL_METRICS_EXPORTER=prometheus` and no `OTEL_EXPORTER_PROMETHEUS_HOST` or `OTEL_EXPORTER_PROMETHEUS_PORT` now serves there, not on `localhost:9464`.
