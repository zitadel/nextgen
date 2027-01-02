# Standards

| Standard | Where |
| --- | --- |
| OAuth 2.0 (RFC 6749), bearer tokens (RFC 6750) | Login, token requests, API answers |
| PKCE (RFC 7636) | Every login, `S256` |
| Authorization server issuer identification (RFC 9207) | Every login callback |
| OpenID Connect Core | ID token checks |
| OAuth 2.0 for native apps (RFC 8252) | `ZitadelLoopbackLogin` |
| Resource indicators (RFC 8707) | `resources` of a login, `accessTokenFor`, MCP client |
| Step-up authentication (RFC 9470) | `stepUp`, `ZitadelAssurance` |
| Token revocation (RFC 7009) | `logout`, `revoke` |
| Token introspection (RFC 7662) | `ZitadelRemoteVerifier` |
| JWT access tokens (RFC 9068) | `ZitadelLocalVerifier` |
| JWT assertions (RFC 7523) | `ZitadelSignedCredential`, assertion grant |
| Authorization server metadata (RFC 8414), OpenID discovery | Discovery |
| Protected resource metadata (RFC 9728) | `resource()->document()`, `ZitadelMcpEndpoint` |
| OpenID Connect RP-Initiated Logout and Back-Channel Logout | Logout |
| DPoP (RFC 9449), tokens bound to a key | `dpop` option, `ZitadelDPoPSender`, `ZitadelDPoPChecker` |
| HTTP message signatures (RFC 9421), content digest (RFC 9530) | Signature sender and checker |
| Problem details (RFC 9457) | `problemDetails`, `ZitadelProblem` |
| Client ID Metadata Documents | `ZitadelClientDocument` |
| MCP authorization | `ZitadelMcpEndpoint`, `ZitadelMcpClient` |

## ZITADEL versions

The default dialect is Nextgen (`ZitadelV5Dialect`): `team:` and `idp:` scopes, and the `team_id` and `roles` claims. For ZITADEL v4, pass `new ZitadelAuthOptions(dialect: new ZitadelV4Dialect())`, which uses `urn:zitadel:` scopes and roles as an object by name. Facts of v4 that matter: access tokens are opaque by default, a refresh token works once, and `resource` at login is ignored, so put the project ID into `audiences`.
