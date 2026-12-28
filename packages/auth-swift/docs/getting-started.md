# Getting started

The library needs Swift 6 and, on Linux, `libcurl4-openssl-dev`. `ZitadelAuth` holds every part. Build it once.

```swift
import ZitadelAuth

let auth = try ZitadelAuth(ZitadelAuthConfig.fromEnv())

// /auth/login, the callback and logout.
let routes = try auth.routes()
```

## Settings

`ZitadelAuthConfig.fromEnv` reads these variables. The same values can be given to `ZitadelAuthConfig(...)`.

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

## Supported frameworks

| Framework | Package | Product | Tested |
| --- | --- | --- | --- |
| Vapor 4 | `vapor-adapter/` | `ZitadelVaporMiddleware`, `ZitadelVaporGuard` | Compiled only |
| Hummingbird 2 | `hummingbird-adapter/` | `ZitadelHummingbirdMiddleware`, `ZitadelHummingbirdGuard` | Compiled only |
| Official MCP Swift SDK 1.0 | `mcp-adapter/` | `ZitadelMcpSDKHandler` (server), `ZitadelMcpTransport` (client), `ZitadelPinnedHttpClient` | Compiled only |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it. Every other server works through `ZitadelHttpRequest` and `ZitadelHttpResponse`.

The proxy of the hosted login tells ZITADEL the peer address with Hummingbird only when the context is a `RemoteAddressRequestContext`.
