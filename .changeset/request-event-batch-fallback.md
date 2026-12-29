---
"@zitadel/server": patch
---

Request events are written one at a time when writing them as a batch fails, and a request to start a login flow names its project on its event once the project serves the request. A request the project does not serve, because its origin is not allowed or nothing is deployed, leaves no request event.
