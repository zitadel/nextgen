---
"@zitadel/sdk-resource": minor
"@zitadel/sdk-core": minor
---

New package `@zitadel/sdk-resource` protects an API or MCP server with Zitadel: `createZitadelResource` verifies access tokens and answers `401` with the protected-resource metadata, and `zitadelMcp` from `./mcp` wires it into `@modelcontextprotocol/server` ([README](https://github.com/zitadel/nextgen/tree/main/packages/sdk-resource#readme)). `verifyJwt` verifies `EdDSA` (Ed25519), which Zitadel signs project tokens with, and takes `jwksUri` and `additionalIssuers`.
