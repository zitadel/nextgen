# zitadel-auth for Swift

Login, sessions, API protection and MCP server protection for server-side Swift 6 (Linux and macOS 14 or later) applications that use ZITADEL. The library is not released yet.

## Install

Add the package by path. SwiftPM needs `Package.swift` at the root of a repository, so a URL dependency is not possible yet.

```swift
.package(path: "../auth-swift")
```

Products: `ZitadelAuth` and `ZitadelAuthTestKit`. The only dependency is swift-crypto.

## Supported frameworks

| Framework | Package | Product | Tested |
| --- | --- | --- | --- |
| Vapor 4 | `vapor-adapter/` | `ZitadelVaporMiddleware`, `ZitadelVaporGuard` | Compiled only |
| Hummingbird 2 | `hummingbird-adapter/` | `ZitadelHummingbirdMiddleware`, `ZitadelHummingbirdGuard` | Compiled only |
| Official MCP Swift SDK 1.0 | `mcp-adapter/` | `ZitadelMcpSDKHandler` (server), `ZitadelMcpTransport` (client), `ZitadelPinnedHttpClient` | Compiled only |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

Every other server works through `ZitadelHttpRequest` and `ZitadelHttpResponse`.

## Quick start

```swift
import ZitadelAuth

let auth = try ZitadelAuth(ZitadelAuthConfig.fromEnv())

// /auth/login, the callback and logout.
let routes = try auth.routes()
```

```swift
let guards = auth.guards
let page = try guards.login()
let admin = try guards.all([page, guards.role(ZitadelRole("admin")), guards.stepUp(ZitadelAssurance(mfa: true, maxAgeSeconds: 300))])
```

```swift
let api = try auth.resource(ZitadelResourceUrl("https://api.example.com"))
```

A guard decides about a request with `decide`, or runs your handler with `wrap`.

## Configuration

| Variable | Meaning |
| --- | --- |
| `ZITADEL_ISSUER` | The address of ZITADEL. `https`, or `http` on a loopback host |
| `ZITADEL_CLIENT_ID` | The ID of your application |
| `ZITADEL_CLIENT_SECRET` | The secret of a confidential application. Leave the variable out for a public one |
| `ZITADEL_REDIRECT_URL` | The address of the login callback |
| `ZITADEL_SECRET` | Encrypts cookies, at least 32 bytes. Several values separated by commas rotate it |
| `ZITADEL_SESSION_IDLE` | Seconds without use after which a session ends |
| `ZITADEL_SESSION_MAX` | Seconds after which a session ends in every case |
| `ZITADEL_URL`, `ZITADEL_PROJECT_ID`, `ZITADEL_PROJECT_SECRET` | The hosted mode, without a client ID |

When one of the four web login variables is set, all of them are needed. A variable that is set but empty is refused.

Parts such as the session source, the decider, DPoP or the token verifier are replaced with `ZitadelAuthOptions`.

## Guides

[Getting started](docs/getting-started.md), [login](docs/login.md), [web components](docs/web-components.md), [logout](docs/logout.md), [sessions](docs/sessions.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md), [stolen token protection](docs/stolen-token-protection.md), [permission](docs/permission.md), [MCP](docs/mcp.md), [errors](docs/errors.md), [testing](docs/testing.md), [own implementations](docs/own-implementations.md), [standards](docs/standards.md).

## Examples

[examples/mcp](examples/mcp) is the to-do demo: an MCP server with AuthZEN decisions. `make demo` in that folder runs it.

## License

MIT. See [LICENSE](LICENSE).
