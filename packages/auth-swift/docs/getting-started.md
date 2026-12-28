# Getting started

## Install

The library needs Swift 6 and macOS 14 or later, or Linux. On Linux it also needs `libcurl4-openssl-dev`. The library is not released yet, so add it by path:

```swift
.package(path: "../auth-swift")
```

## Configure

`ZitadelAuthConfig.fromEnv` reads these variables. You can also give the same values to `ZitadelAuthConfig(...)`.

| Variable | Meaning |
| --- | --- |
| `ZITADEL_ISSUER` | The address of ZITADEL. `https`, or `http` on a loopback host |
| `ZITADEL_CLIENT_ID` | The ID of your application |
| `ZITADEL_CLIENT_SECRET` | The secret of a confidential application. Leave the variable out for a public one |
| `ZITADEL_REDIRECT_URL` | The address of the login callback |
| `ZITADEL_SECRET` | Encrypts cookies, at least 32 bytes. Several values separated by commas rotate it |
| `ZITADEL_SESSION_IDLE` | Seconds without use after which a session ends |
| `ZITADEL_SESSION_MAX` | Seconds after which a session ends in every case |
| `ZITADEL_URL`, `ZITADEL_PROJECT_ID`, `ZITADEL_PROJECT_SECRET` | The [hosted mode](web-components.md), without a client ID |

When one of the four web login variables is set, all of them are needed. A variable that is set but empty is refused.

```swift
import ZitadelAuth

let auth = try ZitadelAuth(ZitadelAuthConfig.fromEnv())
```

The initializer does not call the server. Call `try await auth.ready()` to fail at start instead of at the first request.

## Serve the login routes

With Hummingbird, one middleware serves `/auth/login`, the callback and logout, and loads the session of each request.

```swift
import Hummingbird
import ZitadelAuth
import ZitadelAuthHummingbird

let router = Router()
router.add(middleware: try ZitadelHummingbirdMiddleware<BasicRequestContext>(auth))
let orders = ZitadelHummingbirdGuard<BasicRequestContext>(try auth.guards.login())
router.get("/orders") { request, _ in
    try await orders.protect(request) { caller in
        Response(status: .ok, headers: [.contentType: "text/plain"], body: .init(byteBuffer: .init(string: caller.session?.userId.value ?? "")))
    }
}
```

On Zitadel v4, access tokens carry the project ID as audience. Set `audiences` of an API to the project ID.

## Supported frameworks

| Framework | How to integrate | Tested |
| --- | --- | --- |
| Hummingbird 2 | `ZitadelHummingbirdMiddleware` and `ZitadelHummingbirdGuard` of `hummingbird-adapter/` | Yes |
| Official MCP Swift SDK | `ZitadelMcpSDKHandler`, `ZitadelMcpTransport` and `ZitadelPinnedHttpClient` of `mcp-adapter/` | Yes |
| Vapor 4 | `ZitadelVaporMiddleware` and `ZitadelVaporGuard` of `vapor-adapter/` | Compiled only |
| Other servers | `auth.routes()` and the guards take a `ZitadelHttpRequest` | No |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

The proxy of the hosted login tells ZITADEL the peer address with Hummingbird only when the context is a `RemoteAddressRequestContext`.
