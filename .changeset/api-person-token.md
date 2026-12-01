---
"@zitadel/server": minor
"@zitadel/api": minor
---

With `oauth.enabled`, the management API takes an access token the platform project's issuer signed for a person, as a bearer. The person acts with the grants their Console session has, on the operations a Console session may call, and the token's scopes are a ceiling on them: an operation that names a scope the token was not issued with answers `403` with the new error code `auth.scope_insufficient`, which those operations now list. The token ends when the person's session does. The platform project's issuer signs such a token for an authorization request that names the API with `resource` (RFC 8707), by the API's URL or the MCP endpoint's, with the scopes of the API it asks for: a resource the issuer has no API for answers `invalid_target`, and a scope the API does not define `invalid_scope`. The MCP endpoint shows such a token the tools its scopes cover, and takes a token issued for the endpoint itself, which the API takes on the endpoint's calls only.
