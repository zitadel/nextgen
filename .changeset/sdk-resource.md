---
"@zitadel/sdk-core": minor
---

`verifyJwt` verifies `EdDSA` (Ed25519) tokens, which Zitadel signs project access tokens with, and takes `jwksUri` and `additionalIssuers` for a resource server that reads them from the issuer's metadata, and `requireExpiry: false` for a signed record without `exp`, such as a decision receipt ([README](https://github.com/zitadel/nextgen/tree/main/packages/sdk-core#readme)).
