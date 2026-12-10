---
"@zitadel/server": patch
---

The server can report every Error log line, a server fault or a panic, to Sentry as an issue: set `instrumentation.sentry.dsn` (`NEXTGEN_INSTRUMENTATION_SENTRY_DSN`; the cloud launcher takes `SENTRY_DSN`) and optionally `instrumentation.sentry.environment`. Each event carries the error's cause chain, the stack it was raised with, the line's attributes and its trace and span ids; spans and logs stay on OTLP. Without a DSN nothing changes.
