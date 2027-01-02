---
name: zitadel-auth-swift
description: Add ZITADEL login, sessions, logout, route guards, API protection and MCP server protection to a server-side Swift application with the zitadel-auth library. Use when writing Swift code that authenticates users or checks access tokens of ZITADEL.
---

# Zitadel auth for Swift

## Supported frameworks

| Framework | How to integrate | Tested |
| --- | --- | --- |
| Hummingbird 2 | `ZitadelHummingbirdMiddleware` and `ZitadelHummingbirdGuard` of `hummingbird-adapter/` | Yes |
| Official MCP Swift SDK | `ZitadelMcpSDKHandler`, `ZitadelMcpTransport` and `ZitadelPinnedHttpClient` of `mcp-adapter/` | Yes |
| Vapor 4 | `ZitadelVaporMiddleware` and `ZitadelVaporGuard` of `vapor-adapter/` | Compiled only |
| Other servers | `auth.routes()` and the guards take a `ZitadelHttpRequest` | No |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

## Rules

- Read the signature in `Sources/` before you use a type. Public names start with `Zitadel`.
- An HTTP client of your own must not follow redirects and must have a time limit.
- Never print tokens or secrets.
- With several servers give a shared cache, never `ZitadelMemoryCache`.
- The library reads Nextgen (`ZitadelV5Dialect`) by default. For ZITADEL v4, pass `dialect: ZitadelV4Dialect()` in `ZitadelAuthOptions`, set `audiences` to the project ID, and give the API a client secret. The list replaces the resource address.
- A guard redirects only a browser page load (`GET` or `HEAD` that accepts `text/html`, with no `Authorization` header). Any other request gets 401 with `WWW-Authenticate`.
- Do not write your own token checks. Use a guard, a resource or the endpoint.
- Logout is `POST`.

## Getting started

```swift
import ZitadelAuth

let auth = try ZitadelAuth(ZitadelAuthConfig.fromEnv())
// /auth/login, the callback and logout.
let routes = try auth.routes()
```

With Hummingbird, add `ZitadelHummingbirdMiddleware<BasicRequestContext>(auth)` to the router; it serves these routes. With Vapor, add `ZitadelVaporMiddleware(auth)`.

## Login and routes

Guards: `auth.guards.login()`, `signedOut`, `reject`, `role`, `scope`, `permission`, `stepUp`, `actor`, and `ZitadelAllGuards`. Run a handler with `guard.wrap`, or with the `protect` of the adapter guard. A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. `auth.login.start` starts a login in your own handler. `ZitadelLoopbackLogin(auth.login)` logs in a command-line tool.

## API

```swift
let api = try auth.resource(ZitadelResourceUrl("https://api.example.com"))
```

Opaque tokens need a client secret. `auth.tokens.service()` gets a token for a job.

One user and client can hold 5000 unexpired proofs, set with `maxProofsPerUser`. The next proof gets 429 `proof_limit_reached`. A store of your own implements `addWithinLimit` of `ZitadelCache` in one atomic step.

## MCP

`ZitadelMcpEndpoint(auth, ZitadelMcpSDKHandler { ... }, ZitadelMcpEndpointOptions(resourceURL:))` protects a server. Rules go into `_meta` with `ZitadelPolicyMeta`. `ZitadelMcpClient` calls a server; an own `services.http` must connect to the `pinnedAddress` of a request.

## Sessions and hosted mode

The default session is a sealed cookie; `ZitadelStoredSession` keeps it in a store. Without a client ID and with `ZITADEL_PROJECT_ID`, the login runs in the web components.

## Permissions

`auth.can`, `auth.canAll`, `auth.decide`.

## Errors

`ZitadelAuthError.code` is stable. The codes are in [docs/errors.md](docs/errors.md). `temporary` errors answer 503, or 429 for `proof_limit_reached`.

## Testing

`ZitadelFakeIssuer` in `ZitadelAuthTestKit`; `ZitadelAuthOptions(services: issuer.services)`.

Guides are in `docs/`.
