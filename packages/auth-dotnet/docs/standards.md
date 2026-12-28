# Standards

| Standard | Where |
| --- | --- |
| OAuth 2.0 (RFC 6749), bearer tokens (RFC 6750) | Login, token requests, API answers |
| PKCE (RFC 7636) | Every login, `S256` |
| Authorization server issuer identification (RFC 9207) | Every login callback |
| OpenID Connect Core | ID token checks |
| OAuth 2.0 for native apps (RFC 8252) | `ZitadelLoopbackLogin` |
| Resource indicators (RFC 8707) | `Resources` of a login, `AccessTokenForAsync`, MCP client |
| Step-up authentication (RFC 9470) | `Guards.StepUp`, `ZitadelAssurance` |
| Token revocation (RFC 7009) | Logout, `RevokeAsync` |
| Token introspection (RFC 7662) | `ZitadelRemoteVerifier` |
| JWT (RFC 7519, 8725), JWE (RFC 7516), JWK thumbprint (RFC 7638) | Token and key handling |
| JWT access tokens (RFC 9068) | `ZitadelLocalVerifier` |
| JWT assertions (RFC 7523) | `ZitadelSignedCredential`, assertion grant |
| Authorization server metadata (RFC 8414), OpenID discovery | Discovery |
| Protected resource metadata (RFC 9728) | `Resource().Document`, `ZitadelMcpEndpoint` |
| OpenID Connect RP-Initiated Logout and Back-Channel Logout | Logout |
| HTTP message signatures (RFC 9421), content digest (RFC 9530) | Signature sender and checker |
| DPoP (RFC 9449) | `Dpop`, `ZitadelDPoPSender`, `ZitadelDPoPChecker` |
| Problem details (RFC 9457) | `ProblemDetails` |
| Client ID Metadata Documents | `ZitadelClientDocument` |
| MCP authorization | `ZitadelMcpEndpoint`, `ZitadelMcpClient` |
| OpenID AuthZEN Authorization API 1.0, COAZ for MCP | `ZitadelAuthZenDecider`, endpoint option `Decider` or `AuthZen` |

## ZITADEL versions

The default dialect is ZITADEL v4: `urn:zitadel:` scopes, roles as an object by name. `ZitadelV5Dialect` is for the next generation. Facts of v4 that matter: access tokens are opaque by default, a refresh token works once, and `resource` at login is ignored, so put the project ID into `audiences`.
