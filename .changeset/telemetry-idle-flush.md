---
"@zitadel/server": patch
---

The server exports its telemetry without holding a response: with `instrumentation.idle_flush` set, the first request after one that left the server idle starts an export of the spans and metric points the server holds in the background, bounded by that duration, while it keeps the instance running. On a host that pauses an idle instance, such as Vercel, an export the pause cut off was lost, about 4% of the server spans in production; waiting for the export before the response instead cost requests far from the telemetry intake 200 to 500 ms. The cloud launcher sets it to one minute on Vercel.
