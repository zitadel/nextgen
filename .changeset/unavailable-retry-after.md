---
"@zitadel/server": patch
---

Every `503` the API answers now carries `Retry-After: 1`, so a client knows it may send the request again after a second.
