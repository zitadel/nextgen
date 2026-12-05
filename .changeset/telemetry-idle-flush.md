---
"@zitadel/server": patch
---

The server can export its telemetry before a response ends: with `instrumentation.idle_flush` set, the request that leaves the server idle waits, up to that long, until the spans and metric points the server holds are exported. On a host that pauses an idle instance, such as Vercel, an export the pause cut off was lost, about 4% of the server spans in production. The cloud launcher sets it to one second on Vercel.
