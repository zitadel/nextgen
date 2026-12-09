---
"@zitadel/server": patch
---

The server starts faster and tells a cold start from a warm one. The first request of a process marks its server span with `faas.coldstart` and how long each step of the start took (`zitadel.start.*_ms`), and every server span names the process that answered it (`zitadel.instance.id`). The OpenAPI document is compacted and compressed on its first request instead of when the process starts, the check of the platform project's seeding runs after the server listens, and in Zitadel Cloud a region opens its database connections while it starts instead of on the first request that needs each.
