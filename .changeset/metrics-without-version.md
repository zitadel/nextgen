---
"@zitadel/server": patch
---

Metrics no longer carry `service.version` or `vcs.ref.head.revision`. Spans and logs still do. A backend that turns resource attributes into tags puts both on every metric, so each deployment started new series of every instrument; with one version per commit that was most of the custom-metric volume.
