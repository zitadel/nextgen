---
"@zitadel/server": patch
---

The hosted cloud no longer sends telemetry to Datadog. The cloud launcher exports traces, metrics and logs only to an OTLP endpoint the environment names (`OTEL_EXPORTER_OTLP_ENDPOINT` or a signal's own), with OpenTelemetry's default cumulative metrics unless `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE` asks for another; a Datadog key on the environment no longer picks a backend. The cloud console no longer loads Datadog RUM.
