---
"@zitadel/server": minor
---

The server can report every Error log line, a server fault or a panic, to Sentry as an issue: set `instrumentation.sentry.dsn` (`NEXTGEN_INSTRUMENTATION_SENTRY_DSN`; the cloud launcher takes `SENTRY_DSN`) and optionally `instrumentation.sentry.environment`. Each event carries the error's cause chain, the stack it was raised with, the line's attributes and its trace and span ids; spans and logs stay on OTLP. With a DSN and no metric exporter, the server also sends its metrics to Sentry Metrics, which takes no OTLP metrics: counters as the count added since the last export, up-down counters and gauges as their value, histograms as distribution samples at the middle of each value's bucket, every `instrumentation.sentry.metric_interval` (default `10s`, `0` for none). Without a DSN nothing changes.
