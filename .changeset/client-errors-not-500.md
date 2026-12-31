---
"@zitadel/server": patch
---

A missing or corrupt encryption key on the server now answers a request with a server error instead of a 401, which signed people out. The API reference no longer lists token and connection errors under 500, and names the errors of a refused `publishConnection` under 400.
