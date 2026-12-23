---
"@zitadel/server": minor
---

An OAuth client that sends DPoP proofs ([RFC 9449](https://www.rfc-editor.org/rfc/rfc9449)) gets tokens bound to its key, which the token endpoint, the API and the MCP endpoint refuse from anyone else. An identity assertion that its issuer bound to a key is taken only with a proof of that key. See [Bind tokens to a client's key](https://preview.zitadel.com/docs/guides/enable-oauth#bind-tokens-to-a-clients-key).
