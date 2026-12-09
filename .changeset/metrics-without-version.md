---
"@zitadel/server": patch
---

Metrics no longer carry `service.version`. Spans and logs still do. A backend such as Datadog turns the version into a tag on every metric, so each deployment started new series of every instrument; with one version per commit that was most of the custom-metric volume.
