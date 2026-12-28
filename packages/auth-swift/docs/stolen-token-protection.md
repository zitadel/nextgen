# Stolen token protection

DPoP (RFC 9449) binds a token to a key. To send proofs, give an ES256 or EdDSA signer as `dpop` in `ZitadelAuthOptions`. To check them, add a `ZitadelDPoPChecker` to the `proofs` of a resource or an MCP endpoint. It and `ZitadelHttpSignatureChecker` need a `ZitadelReplayGuard` over a cache that all servers share. A proof is never sent to another origin.
