---
"@zitadel/server": patch
---

Audit events are written in one database round trip, and requests that record several events, such as session creation, session exchange, token grants, and authorization code redemption, write them together in one statement.
