---
"@zitadel/server": minor
---

The OAuth server serves userinfo at each issuer's `userinfo_endpoint`, which its RFC 8414 metadata now names. It answers `sub` for an access token issued to the client without `resource`, sent as a bearer token in the `Authorization` header or the form body, while the token's session or refresh grant still stands. It answers a token for an API, or one that ended, with `401` and `invalid_token`. Every access token now carries `sid`, not only one for an API.
