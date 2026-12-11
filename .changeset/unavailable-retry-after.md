---
"@zitadel/server": patch
---

Every `503` an API operation answers now carries `Retry-After: 1`, so a client knows it may send the request again after a second. The OAuth endpoints (`/oauth/v2/...`) answer `temporarily_unavailable` without it.
