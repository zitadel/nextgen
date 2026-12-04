---
"@zitadel/server": minor
---

A client can end its own connection: every issuer now serves an RFC 7009 `revocation_endpoint`, named in its metadata, where a client revokes a refresh token, authenticated as at the token endpoint. Revoking any refresh token of a grant ends the whole grant, and every access token issued from it is refused from its next call; an access token alone answers `unsupported_token_type`. An administrator who may set a user's password can also disconnect every app of that user with `revokeUserConsents` (`DELETE /users/{user_id}/consents`), the counterpart of `revokeMyConsents`. Each writes `auth.token.revoked`, with `reason` `client_revoked` or `admin_revoked`.
