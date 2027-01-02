# Getting started

## Install

The library needs JDK 21, and your application brings Ktor 3.6 for the adapter. The library is not released yet: run `make build` in `packages/auth-kotlin`, then add `core/build/libs/core-<version>.jar` to your build by file path. The `core` artifact has one runtime dependency, the Kotlin standard library, and Ktor is `compileOnly` there. For MCP, add `mcp/build/libs/mcp-<version>.jar` too.

## Configure

`ZitadelAuth` holds every part. Build it once. Building it does no network call.

```kotlin
val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()))
auth.ready()
```

`ready()` is optional. It reads the discovery document and the keys, and fails when the server cannot be used, so call it at start if you want that failure at start and not at the first request.

| Variable | Meaning |
| --- | --- |
| `ZITADEL_ISSUER` | The address of ZITADEL. `https`, or `http` on a loopback host. Required unless the hosted mode is used. |
| `ZITADEL_CLIENT_ID` | The ID of your application. Login and logout need it; an API needs none. |
| `ZITADEL_CLIENT_SECRET` | The secret of a confidential application. |
| `ZITADEL_REDIRECT_URL` | The address of the login callback, such as `https://app.example.com/auth/callback`. |
| `ZITADEL_SECRET` | Encrypts cookies, at least 32 bytes. Several values separated by commas rotate the secret. |
| `ZITADEL_SESSION_IDLE` | Seconds without use after which a session ends. |
| `ZITADEL_SESSION_MAX` | Seconds after which a session ends in every case. |
| `ZITADEL_URL` | The address of ZITADEL for the hosted mode. |
| `ZITADEL_PROJECT_ID` | The project of the hosted mode. It selects the hosted mode when `ZITADEL_CLIENT_ID` is not set. |
| `ZITADEL_PROJECT_SECRET` | The secret of the project. Hosted mode only. |

The four web-login variables, from `ZITADEL_REDIRECT_URL` to `ZITADEL_SESSION_MAX`, go together: when one of them is set, all four are needed. The hosted mode needs `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`. In code, use `ZitadelAuthConfig.builder()`.

`ZitadelAuthOptions.builder()` takes your HTTP transport, clock, cache, locker, decider, session source, dialect and more. Each option is optional. The defaults keep state in memory of one process: with several processes, give a shared `cache` and `locker`.

The dialect is the ZITADEL version that the tokens come from. The library reads Nextgen, the v5 dialect, by default. For ZITADEL v4, pass `ZitadelV4Dialect` in the options.

```kotlin
val auth =
    ZitadelAuth(
        ZitadelAuthConfig.fromEnv(System.getenv()),
        ZitadelAuthOptions.builder().dialect(ZitadelV4Dialect()).build(),
    )
```

On ZITADEL v4, access tokens carry the project ID as audience. Set the audiences of an API to the project ID.

## Serve the login routes

The Ktor adapter does not mount the login, callback, logout or back-channel logout routes. `auth.routes()` answers those paths from a `ZitadelHttpRequest`, and an application that needs them maps its own Ktor routes to it. The guards of the adapter read the session cookie without those routes. Read [login](login.md), [sessions](sessions.md), [logout](logout.md), [guards](guards.md), [API protection](api-protection.md) and [MCP](mcp.md) next.

## Supported frameworks

The Ktor adapter is in the `core` artifact, in the `com.zitadel.auth.ktor` package, and the MCP adapter is in the `mcp` artifact, in the `com.zitadel.auth.mcp` package.

| Framework | Package | Tested |
| --- | --- | --- |
| Ktor server 3.6 (Netty) | `com.zitadel.auth.ktor` | Yes: unit tests with Ktor's test host, and a Netty server run over HTTP |
| Kotlin MCP SDK 0.17 (`kotlin-sdk-server`) | `com.zitadel.auth.mcp` | Yes: unit tests of the adapter |

Other Ktor engines use the same plugin. They have not been run. The library has no adapter for Servlet, Jakarta REST or another framework.
