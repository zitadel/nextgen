---
name: zitadel-auth-swift
description: Add ZITADEL login, sessions, logout, route guards, API protection and MCP server protection to a server-side Swift application with the zitadel-auth library. Use when writing Swift code that authenticates users or checks access tokens of ZITADEL.
---

# Zitadel auth for Swift

## Supported frameworks

| Framework | Package | Product |
| --- | --- | --- |
| Vapor 4 | `vapor-adapter/` | `ZitadelVaporMiddleware`, `ZitadelVaporGuard` |
| Hummingbird 2 | `hummingbird-adapter/` | `ZitadelHummingbirdMiddleware`, `ZitadelHummingbirdGuard` |
| Official MCP Swift SDK 1.0 | `mcp-adapter/` | `ZitadelMcpSDKHandler` (server), `ZitadelMcpTransport` (client), `ZitadelPinnedHttpClient` |

## Rules

- Read the signature in `Sources/` before you use a type. Public names start with `Zitadel`.
- An HTTP client of your own must not follow redirects and must have a time limit.
- Never print tokens or secrets.
- With several servers give a shared cache, never `ZitadelMemoryCache`.
- ZITADEL v4: add the project ID to `audiences`, and give the API a client secret.
- Do not write your own token checks. Use a guard, a resource or the endpoint.
- Logout is `POST`.

## Start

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

Guides are in `docs/`.
