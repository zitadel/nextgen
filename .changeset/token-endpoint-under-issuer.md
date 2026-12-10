---
"@zitadel/server": patch
---

A customer project's authorization server metadata names its token, revocation and userinfo endpoints under the issuer, on the app's own domain through its proxy, so clients that refuse a token endpoint on another domain, such as Claude, can connect. `jwks_uri` stays on the server, which still answers the other three there too.
