---
"@zitadel/server": patch
---

Request events are written one at a time when writing them as a batch fails, and a request to start a login flow names its project on its event once the project serves the request. One the project refuses, such as from an origin it does not allow, is not recorded.
