---
"@zitadel/server": minor
---

`instrumentation.metric.drop` (`NEXTGEN_INSTRUMENTATION_METRIC_DROP`) names metric instruments the server records and exports nothing for, such as `db.client.operation.duration` and `ogen.server.duration` on a backend that bills per series and already times requests and statements from their spans. A name that is not one of the server's instruments stops the server from starting. See [Metrics](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md#metrics).
