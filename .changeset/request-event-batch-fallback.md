---
"@zitadel/server": patch
---

Request events are written one at a time when writing them as a batch fails, and a request to start a login flow names its project on its event once the project is found.
