# Zitadel auth

Pre-release, not published. Kotlin on the JVM. This package holds the auth library for Kotlin: login, sessions, route guards, API protection and the MCP server. The Ktor adapter is in the `com.zitadel.auth.ktor` package of the `auth` artifact.

| Artifact | Contents |
| --- | --- |
| `auth` (`core/`) | The library. Its only runtime dependency is the Kotlin standard library. Ktor is `compileOnly`: the application brings Ktor. |
| `mcp` (`mcp/`) | Reserved for the MCP SDK code. It has no sources yet. |

## Install

The library needs JDK 21. It is not released yet, so build it in `packages/auth-kotlin` with `make build`, and add the built `core/build/libs/core-<version>.jar` to your build by file path. Add Ktor 3 to your application. The adapter is tested with Ktor 3.6.1.

## Supported frameworks

| Framework | Adapter | Tested |
| --- | --- | --- |
| Ktor server 3.6 (Netty) | `com.zitadel.auth.ktor` | Yes, by the unit tests and a running Netty server |

Other Ktor engines use the same plugin, but only Netty is run here.

## Quick start

Read the settings from the environment, then install the plugin in the route block that it protects.

```kotlin
val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()))
val api =
    ZitadelRejectOptions.of(
        ZitadelExpectation(ZitadelIssuer.of(issuer), ZitadelAudience.of(audience)),
    )

routing {
    route("/admin") {
        install(ZitadelGuardPlugin) {
            guard = auth.guards().role(ZitadelRole.of("admin"), api, null)
        }
        get {
            call.respondText("hello ${ZitadelKtor.principal(call)?.id?.value}")
        }
    }
}
```

The `ZitadelGuardPlugin` runs the guard before the handler. A call without a token gets 401. A call whose caller fails the guard gets 403. A guard that redirects, such as a login guard for a browser, sends the redirect with its cookies. A guard answers with its own status and headers, so the adapter adds no response of its own.

## Reading the caller

`ZitadelKtor.principal(call)` returns the caller of a call that the guards let through, or `null`. `ZitadelKtor.session(call)` returns the user session of a browser call, or `null`.

## Nested routes

Install the plugin in each route block that needs a guard. A call runs the guards of every route above it, outermost first, and the handler runs only when all of them let the call through. Each guard runs once per call.

```kotlin
route("/outer") {
    install(ZitadelGuardPlugin) { guard = auth.guards().login() }
    route("/inner") {
        install(ZitadelGuardPlugin) { guard = auth.guards().role(ZitadelRole.of("admin"), api, null) }
        get { call.respondText("ok") }
    }
}
```

Guards are matched by the path of their route. Two routes with the same path in one application share the match, so give each route its own path.

## Signed requests

A request with a `signature-input` header, such as an HTTP signature, has its body read for the guards, up to 1 MiB. The handler still receives the body.

## Limits

- The adapter reads Ktor's internal receive API (`setReceiveChannel`). It is opted in with the `InternalAPI` annotation and is pinned to Ktor 3.6 here. A Ktor upgrade can break it, so test it first.
- A proceed with headers, such as a DPoP nonce, sends those headers on the response. No test covers that path yet.

## Testing

Use the testkit in `com.zitadel.auth.testkit`: `ZitadelFakeIssuer` signs tokens for `ZitadelFakeUser` values, and `ZitadelFixedClock` holds the time. Run the tests with `make test` in `packages/auth-kotlin`.

## Configuration

`ZitadelAuthConfig.fromEnv(env)` reads the settings from a map of variables, or `ZitadelAuthConfig.builder()` sets them in code. Keep secrets in `.env`, and never commit it.
