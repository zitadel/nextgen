# zitadel-auth for Swift

Login, sessions, API protection and MCP server protection for server-side Swift 6 (Linux and macOS 14 or later) applications that use ZITADEL. The library is not released yet.

## Install

Add the package by path. SwiftPM needs `Package.swift` at the root of a repository, so a URL dependency is not possible yet.

```swift
.package(path: "../auth-swift")
```

Products: `ZitadelAuth` and `ZitadelAuthTestKit`. The only package dependency is swift-crypto. The library also links the system libcurl, so on Linux install `libcurl4-openssl-dev`.

## Supported frameworks

| Framework | How to integrate | Tested |
| --- | --- | --- |
| Hummingbird 2 | `ZitadelHummingbirdMiddleware` and `ZitadelHummingbirdGuard` of `hummingbird-adapter/` | Yes |
| Official MCP Swift SDK | `ZitadelMcpSDKHandler`, `ZitadelMcpTransport` and `ZitadelPinnedHttpClient` of `mcp-adapter/` | Yes |
| Vapor 4 | `ZitadelVaporMiddleware` and `ZitadelVaporGuard` of `vapor-adapter/` | Compiled only |
| Other servers | `auth.routes()` and the guards take a `ZitadelHttpRequest` | No |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

## Quick start

```swift
import Hummingbird
import ZitadelAuth
import ZitadelAuthHummingbird

let auth = try ZitadelAuth(ZitadelAuthConfig.fromEnv())
let router = Router()
// /auth/login, the callback, logout and the session of each request.
router.add(middleware: try ZitadelHummingbirdMiddleware<BasicRequestContext>(auth))
```

## Protect routes

```swift
let page = try auth.guards.login()
let admin = try ZitadelAllGuards([
    page, auth.guards.role(ZitadelRole("admin")),
    auth.guards.stepUp(ZitadelAssurance(mfa: true, maxAgeSeconds: 300)),
])
```

A guard decides about a request with `decide`, runs your handler with `wrap`, or protects a route of Hummingbird or Vapor with the `protect` of the adapter guard. A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before. Only a browser page load (a `GET` or `HEAD` that accepts `text/html`, with no `Authorization` header) is redirected to the login. Any other request gets 401 with a `WWW-Authenticate` challenge. See [guards](docs/guards.md).

## Protect an API

```swift
let api = try auth.resource(ZitadelResourceUrl("https://api.example.com"))
return await api.wrap(request) { _, caller in
    ZitadelHttpResponse(status: 200, body: Data((caller.principal?.id.value ?? "").utf8))
}
```

See [API protection](docs/api-protection.md).

## MCP

`ZitadelMcpEndpoint` protects an MCP server and `ZitadelMcpClient` calls one. See [MCP](docs/mcp.md).

## Sessions, logout and the hosted mode

The session is a sealed cookie, or a record in your store. Logout is `POST /auth/logout`. Without a client ID, `ZITADEL_PROJECT_ID` turns on the login of the Zitadel web components. See [sessions](docs/sessions.md), [logout](docs/logout.md) and [web components](docs/web-components.md).

## Permissions

`try await auth.can(principal, .role(ZitadelRole("admin")))` answers from the token. See [permission](docs/permission.md).

## Configuration

The library reads Nextgen tokens by default. For ZITADEL v4, pass `dialect: ZitadelV4Dialect()` in `ZitadelAuthOptions`, or the roles and the team of a token are not read.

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

`ZitadelAuthConfig.leewaySeconds` is the accepted clock difference, 60 by default and at most 300.

Parts such as the session source, the decider, DPoP or the token verifier are replaced with `ZitadelAuthOptions`.

`ZitadelDPoPChecker` takes `maxProofsPerUser` (default 5000), see [stolen token protection](docs/stolen-token-protection.md).

## Guides

[Getting started](docs/getting-started.md), [frameworks](docs/frameworks.md), [login](docs/login.md), [web components](docs/web-components.md), [logout](docs/logout.md), [sessions](docs/sessions.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md), [stolen token protection](docs/stolen-token-protection.md), [permission](docs/permission.md), [MCP](docs/mcp.md), [errors](docs/errors.md), [testing](docs/testing.md), [own implementations](docs/own-implementations.md), [standards](docs/standards.md).

## Testing

`ZitadelFakeIssuer` of `ZitadelAuthTestKit` is a login server in the test process. See [testing](docs/testing.md).

## Examples

| Example | What it shows |
| --- | --- |
| [web](examples/web) | Login, a stored session and a token for an API |
| [api](examples/api) | An API with a role check |
| [hosted](examples/hosted) | The login of the web components |
| [mcp](examples/mcp) | A to-do MCP server that needs a scope per tool. `make serve` in that folder runs it |

## License

MIT. See [LICENSE](LICENSE).
