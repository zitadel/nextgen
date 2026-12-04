---
"@zitadel/server": minor
---

The platform project's issuer accepts identity assertions with the JWT bearer grant, MCP's enterprise-managed authorization, from the issuers an IdP connection with the new `identity_assertion` protocol trusts. The connection names the issuer and, in `teams`, the teams of the platform project it maps the issuer's people into: an active member of one of them, found by email, gets a 30-minute access token that only reads, with no refresh token. The new `oauth.trusted_assertion_issuers` setting writes these connections when the server seeds ([Configuration](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md)); empty by default, which accepts no assertion and leaves the grant out of the issuer's metadata. Only the platform project takes such a connection: any other project's is refused with `idp.protocol_unavailable`.
