# Zitadel auth

Pre-release, not published. Kotlin on the JVM. This package holds the auth library for Kotlin: login, sessions, route guards, API protection and the MCP server. The Ktor adapter is in the `com.zitadel.auth.ktor` package of the `auth` artifact, and the Kotlin MCP SDK adapter is in the `com.zitadel.auth.mcp` package of the `mcp` artifact.

| Artifact | Contents |
| --- | --- |
| `auth` (`core/`) | The library. Its only runtime dependency is the Kotlin standard library. Ktor is `compileOnly`: the application brings Ktor, and `ktor-server-auth` too when it uses `authenticate`. |
| `mcp` (`mcp/`) | The MCP adapter for the Kotlin MCP SDK (`kotlin-sdk-server` 0.17.0). That SDK is its only extra dependency, and it brings Ktor. |

## Install

The library needs JDK 21. It is not released yet, so build it in `packages/auth-kotlin` with `make build`, and add the built `core/build/libs/core-<version>.jar` and, for MCP, `mcp/build/libs/mcp-<version>.jar` to your build by file path. Add Ktor 3 to your application. The adapters are tested with Ktor 3.6.1.

## Supported frameworks

| Framework | Adapter | Tested |
| --- | --- | --- |
| Ktor server 3.6 (Netty) | `com.zitadel.auth.ktor`, and `com.zitadel.auth.mcp` for the Kotlin MCP SDK 0.17 | Yes: unit tests with Ktor's test host, and a Netty server run over HTTP |

Other Ktor engines use the same plugin. They have not been run.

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

The `ZitadelGuardPlugin` runs the guard before the handler. A call without a token gets 401. A call whose caller fails the guard gets 403. A guard that redirects, such as a login guard for a browser, sends the redirect with its cookies. The guard sets the status, the headers and the body of its refusal or redirect. The adapter answers 413 itself for a signed body over 1 MiB, and 400 for a request target that is not a valid URI.

## Reading the caller

`ZitadelKtor.principal(call)` returns the caller of a call that the guards let through, or `null`. `ZitadelKtor.session(call)` returns the user session of a browser call, or `null`.

## Authentication provider

Install the provider in the `Authentication` plugin, and guard an `authenticate` block with its name. The caller is then the Ktor principal of the call.

```kotlin
install(Authentication) {
    zitadel("zitadel") { guard = auth.guards().role(ZitadelRole.of("admin"), api, null) }
}
routing {
    authenticate("zitadel") {
        get("/api") {
            val caller = call.principal<ZitadelPrincipal>()
        }
    }
}
```

The provider answers like the guard: 401 without a token and 403 without the role, with the guard's headers. The application brings `ktor-server-auth` 3.6.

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

Ktor runs only the nearest install of one plugin on a call. The plugin therefore finds the guards of the routes above it in the route tree, and keeps no registry of paths.

## Routing

- Install `ZitadelGuardPlugin` in a route block, above the methods. Installed in a method block such as `get { }`, it would cover that method only, so the install fails at startup.
- Ktor sends each call to one route. A guard covers the routes below its own block. Where two routes match the same path, Ktor picks the more specific template, and between equally specific templates the one defined first. A static `/users/me` beside a guarded `/users/{id}` takes the calls to `/users/me`. Guard every route that a path can reach.

## Signed requests

A request with a `signature-input` header, such as an HTTP signature, has its body read for the guards, up to 1 MiB. A body over 1 MiB gets 413 and the handler does not run. A body of 1 MiB or less reaches the handler whole. Unsigned bodies are not read.

## MCP with the Kotlin SDK

`zitadelMcp` serves a Kotlin MCP server over streamable HTTP, behind a guard. `zitadelMcpMetadata` serves the protected resource metadata, from an endpoint that the app builds with its options.

```kotlin
val endpoint =
    ZitadelMcpEndpoint(auth, ZitadelMcpEndpoint.Handler { _, _ -> ZitadelHttpResponse.of(404) }, options)
routing { zitadelMcpMetadata(endpoint, "/.well-known/oauth-protected-resource/mcp") }
zitadelMcp(auth, "/mcp", auth.guards().reject(api), listOf("localhost")) { caller ->
    Server(Implementation(name = "app", version = "1"), ServerOptions(capabilities = ServerCapabilities(tools = ServerCapabilities.Tools()))).apply {
        addTool("admin_only", "Needs the admin role", ToolSchema()) {
            CallToolResult(content = listOf(TextContent(text = if (caller.hasRole(admin)) "granted" else "denied")), isError = !caller.hasRole(admin))
        }
    }
}
```

- A session belongs to the principal that created it. A call that names the session with another caller's token gets 404 with no body. The binding lasts 24 hours, and its cache key has the same form as the Java library's.
- The server of each session is built from the principal of its creator, so a tool handler can close over the caller and enforce a role with `caller.hasRole(...)`.
- `allowedHosts` lists the `Host` names that the SDK accepts, because the SDK checks them for DNS rebinding. Null keeps the SDK's localhost list.

### What the MCP adapter does not do yet, compared with `packages/auth-java`

The Java library puts the whole MCP endpoint in front of the server. This adapter does not have these parts yet:

- Tool, prompt and resource lists are not filtered by the rules of the caller.
- Per-tool, per-prompt and per-resource rules (callers, scopes, roles on each item, MFA) are not applied.
- Proofs of possession (DPoP and HTTP signatures) are not checked on MCP requests.
- Server cards, the AI catalog, consent addresses and the origin checks of the endpoint are not served.
- The event stream of a `GET` is not filtered event by event.
- Only streamable HTTP is adapted. The SSE transport is not.

## Limits

- The adapter reads Ktor's internal receive API (`setReceiveChannel` on a pipeline request). It is opted in with the `InternalAPI` annotation and is pinned to Ktor 3.6 here. A Ktor upgrade can break it, so test it first.
- A proceed with headers, such as a DPoP nonce, sends those headers on the response. No test covers that path yet.

## Testing

Use the testkit in `com.zitadel.auth.testkit`: `ZitadelFakeIssuer` signs tokens for `ZitadelFakeUser` values, and `ZitadelFixedClock` holds the time. Run the tests with `make test` in `packages/auth-kotlin`.

## Configuration

`ZitadelAuthConfig.fromEnv(env)` reads the settings from a map of variables, or `ZitadelAuthConfig.builder()` sets them in code. Keep secrets in `.env`, and never commit it.
