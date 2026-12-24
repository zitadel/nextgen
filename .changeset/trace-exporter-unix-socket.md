---
"@zitadel/server": patch
---

The `http` trace exporter can send to a collector on a Unix socket: set `instrumentation.trace.exporter.endpoint` to `unix:///path/to/socket`. In the hosted cloud, the server and its jobs daemon send their spans to Vercel's own trace collector when the environment names no OTLP endpoint for them, so Vercel shows them in the trace of the request.
