# @zitadel/sdk-resource

The server half of an API or MCP server that Zitadel protects. A project declares the API in the `apis` of an application of its login config; this package then verifies the access tokens clients bring for it, answers a request without one so the client finds where to sign in, and serves the API's protected-resource metadata (RFC 9728). It is for developers whose product exposes an API or an MCP server that people, or agents acting for them, call with a Zitadel token.

## Main exports

- {@link index!createZitadelResource} makes the resource once, at module scope, from the project's issuer and the API's identifier.
- {@link index!ZitadelResource.verify} checks a request's token and returns the {@link index!ZitadelCaller}, or throws {@link index!ZitadelUnauthorized}.
- {@link index!ZitadelResource.unauthorized} answers that error with `401` and the metadata URL.
- {@link mcp!zitadelMcp} from `@zitadel/sdk-resource/mcp` wires all of it into `@modelcontextprotocol/server`.

## How it works

The first `verify` reads the issuer's metadata (RFC 8414) once: its `jwks_uri` names the keys, and that URL without `/jwks` is the project's back-channel issuer, which tokens from the client credentials grant carry. A token passes when Zitadel signed it with one of those keys, its `typ` is `at+jwt`, its `aud` holds the API's identifier, it has not expired, and its `iss` is one of the two issuers. The keys are cached in the process and read again when a token names a key the cache lacks.
