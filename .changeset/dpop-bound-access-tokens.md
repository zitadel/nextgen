---
"@zitadel/server": minor
---

The API and the MCP endpoint take an access token that is bound to a client's key only beside a DPoP proof of that key ([RFC 9449](https://www.rfc-editor.org/rfc/rfc9449)), so a leaked one is of no use on its own; the token endpoint does not issue such tokens yet. See [`oauth.dpop_proof_window`](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md#oauth).
