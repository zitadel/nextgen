---
"@zitadel/server": minor
"@zitadel/api": minor
---

With `oauth.enabled`, the management API takes an access token the platform project's issuer signed for a person, as a bearer. The person acts with the grants their Console session has, on the operations a Console session may call, and the token's scopes are a ceiling on them: an operation that names a scope the token was not issued with answers `403` with the new error code `auth.scope_insufficient`, which those operations now list. The token ends when the person's session does. The MCP endpoint shows such a token the tools its scopes cover, and takes a token issued for the endpoint itself, which the API takes on the endpoint's calls only.
