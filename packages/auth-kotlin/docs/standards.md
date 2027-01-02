# Standards

| Standard | Where |
| --- | --- |
| OAuth 2.0 bearer tokens (RFC 6750) | Bearer challenges of the guards and of the protected resources |
| PKCE (RFC 7636) | Every login |
| Authorization server issuer identification (RFC 9207) | Every login callback |
| OpenID Connect ID token checks | `ZitadelIdToken` |
| OAuth 2.0 for native apps (RFC 8252) | `ZitadelLoopbackLogin` |
| Resource indicators (RFC 8707) | `resources` of a login, `accessTokenFor`, the MCP client |
| Step-up authentication (RFC 9470) | `guards().stepUp`, `ZitadelAssurance` |
| Token revocation (RFC 7009) | Logout, `tokens().revoke` |
| Token introspection | `ZitadelRemoteVerifier` |
| JWT access tokens | `ZitadelLocalVerifier` |
| JSON Web Token (RFC 7519), JSON Web Key (RFC 7517), JSON Web Encryption (RFC 7516) | Token and key reading, `ZitadelDecrypter` |
| JWK thumbprint (RFC 7638) | `cnf.jkt` of bound tokens |
| JWT assertions (RFC 7523) | `ZitadelSignedCredential`, the assertion grant |
| Authorization server metadata (RFC 8414), OpenID discovery | `ZitadelDiscovery` |
| Protected resource metadata (RFC 9728) | `resource(...).document()`, `zitadelMcpMetadata` |
| OpenID Connect RP-Initiated Logout and Back-Channel Logout | Logout, `ZitadelBackChannelReceiver` |
| HTTP message signatures (RFC 9421) | `ZitadelHttpSignatureChecker` and its sender |
| DPoP (RFC 9449), tokens bound to a key | `dpop`, `ZitadelDPoPSender`, `ZitadelDPoPChecker` |
| Problem details (RFC 9457) | `problemDetails` options, `ZitadelProblem` |
| Client ID Metadata Documents | `ZitadelClientDocument` |
| MCP authorization | `ZitadelMcpEndpoint`, `ZitadelMcpClient` |

## ZITADEL versions

The default dialect is Nextgen (`ZitadelV5Dialect`). `ZitadelV4Dialect` reads ZITADEL v4: `urn:zitadel:` scopes, and the roles of a project as one claim that maps each role to the organizations that hold it. Pass it in the options to read v4. On v4, add the project ID to the `audiences` of each API, because the project ID is the audience of the access tokens.
