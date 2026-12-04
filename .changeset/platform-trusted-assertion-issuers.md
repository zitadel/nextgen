---
"@zitadel/server": minor
---

The new `oauth.trusted_assertion_issuers` setting lets the platform project's issuer accept identity assertions with the JWT bearer grant, MCP's enterprise-managed authorization, from the issuers it names, each paired with a team of the platform project ([Configuration](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md)). An active member of that team, found by email, gets a 30-minute access token that only reads, with no refresh token. Empty by default, which accepts no assertion and leaves the grant out of the issuer's metadata.
