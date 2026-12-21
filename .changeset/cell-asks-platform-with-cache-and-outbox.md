---
"@zitadel/server": minor
---

A cell now asks the platform about a platform credential over its signed connection and keeps the answer for up to 10 seconds, and a refusal for 1 second, so a revoked role stops working within 10 seconds. When the platform does not answer within 800 ms, a request answers `503 platform.unavailable` with `Retry-After`, never `401` or `403`; a read the cell answered in the last 60 seconds is still served. A cell keeps the platform's project summaries and deletions in step through an outbox it retries until the platform takes them. These calls are not yet served by any server role.
