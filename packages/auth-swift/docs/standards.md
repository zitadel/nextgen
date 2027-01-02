# Standards

| Standard | Where |
| --- | --- |
| OAuth 2.0 (RFC 6749), bearer tokens (RFC 6750) | Login, token requests, API answers |
| PKCE (RFC 7636) | Every login, `S256` |
| Authorization server issuer identification (RFC 9207) | Every login callback |
| OpenID Connect Core | ID token checks |
| OAuth 2.0 for native apps (RFC 8252) | `ZitadelLoopbackLogin` |
| Resource indicators (RFC 8707) | `resources` of a login, `accessTokenFor`, MCP client |
| Step-up authentication (RFC 9470) | `guards.stepUp`, `ZitadelAssurance` |
| Token revocation (RFC 7009) | logout, `revoke` |
| Token introspection (RFC 7662) | `ZitadelRemoteVerifier` |
| JWT access tokens (RFC 9068) | `ZitadelLocalVerifier` |
| JWT assertions (RFC 7523) | `ZitadelSignedCredential`, assertion grant |
| Authorization server metadata (RFC 8414), OpenID discovery | `ZitadelDiscovery` |
| Protected resource metadata (RFC 9728) | `resource().document`, `ZitadelMcpEndpoint` |
| OpenID Connect RP-Initiated Logout and Back-Channel Logout | Logout |
| HTTP message signatures (RFC 9421), content digest (RFC 9530) | Signature sender and checker |
| DPoP (RFC 9449) | `ZitadelDPoPSender`, `ZitadelDPoPChecker` |
| Problem details (RFC 9457) | `problemDetails`, `ZitadelProblem` |
| Client ID Metadata Documents | `ZitadelClientDocument` |
| MCP authorization | `ZitadelMcpEndpoint`, `ZitadelMcpClient` |

## ZITADEL versions

The default dialect is Nextgen, `ZitadelV5Dialect`: roles and the team come from the `roles` and `team_id` claims. ZITADEL v4 is opt-in with `ZitadelV4Dialect`, which reads `urn:zitadel:` scopes and roles as an object by name. A V5 token with a `delegation_id`, or with its client in its own `aud`, is a person, unless its `client_id` is the subject, or the username with no `sid`. V4 ignores `delegation_id`. Facts of v4 that matter: access tokens are opaque by default, a refresh token works once, and `resource` at login is ignored, so put the project ID into `audiences`.
