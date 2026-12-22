---
"@zitadel/server": patch
---

An API or MCP request with an OAuth access token is answered with `503 unavailable` instead of `500` when the database does not answer while the token's signing keys are read, so clients know to retry.
