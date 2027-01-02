# Zitadel auth

Pre-release, not published. Kotlin on the JVM, JDK 21. Login, sessions, logout, back-channel logout, the hosted proxy, API protection, webhooks, MCP server authorization and the MCP client. The Ktor adapter is in the `com.zitadel.auth.ktor` package of the `core` module, and the Kotlin MCP SDK adapter is in the `com.zitadel.auth.mcp` package of the `mcp` module.

| Artifact | Contents |
| --- | --- |
| `core` (`core/`) | The library, with the Ktor adapter in `com.zitadel.auth.ktor`. Its only runtime dependency is the Kotlin standard library. Ktor is `compileOnly`: the application brings Ktor, and `ktor-server-auth` too when it uses `authenticate`. |
| `mcp` (`mcp/`) | The MCP adapter in `com.zitadel.auth.mcp` for the Kotlin MCP SDK (`kotlin-sdk-server` and `kotlin-sdk-client` 0.17.0). Those SDK modules are its only extra dependencies, and they bring Ktor. |

Examples: [web](examples/web), [API](examples/api), [hosted](examples/hosted), [MCP](examples/mcp). They are Gradle subprojects under `examples/`.

Guides: [getting started](docs/getting-started.md), [login](docs/login.md), [sessions](docs/sessions.md),
[logout](docs/logout.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md),
[permission](docs/permission.md), [MCP](docs/mcp.md), [errors](docs/errors.md), [testing](docs/testing.md),
[your own implementations](docs/own-implementations.md), [stolen token protection](docs/stolen-token-protection.md),
[web components](docs/web-components.md), [standards](docs/standards.md), [frameworks](docs/frameworks.md).

## Install

The library needs JDK 21. It is not released yet: run `make build` in `packages/auth-kotlin`, then add `core/build/libs/core-<version>.jar` and, for MCP, `mcp/build/libs/mcp-<version>.jar` to your build by file path. Add Ktor 3 to your application. The adapters are tested with Ktor 3.6.1.

## Supported frameworks

| Framework | Package | Tested |
| --- | --- | --- |
| Ktor server 3.6 (Netty) | `com.zitadel.auth.ktor` | Yes: unit tests with Ktor's test host, and a Netty server run over HTTP |
| Kotlin MCP SDK 0.17 | `com.zitadel.auth.mcp` | Yes: unit tests of the adapter |

Other Ktor engines use the same plugin. They have not been run. The library has no Servlet, Jakarta REST or other framework adapter; see [frameworks](docs/frameworks.md).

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

A call without a token gets 401 with a `WWW-Authenticate` challenge. A call whose caller fails the guard gets 403. A guard that redirects, such as a login guard for a browser page load, sends the redirect with its cookies. The guard sets the status, the headers and the body of its refusal or redirect. The adapter answers 413 itself for a signed body over 1 MiB, and 400 for a request target that is not a valid URI.

## Login

`auth.login()` starts and finishes the login of a browser. The Ktor adapter does not mount the login routes, so the application serves `/auth/login` and `/auth/callback` with those calls. See [login](docs/login.md).

## Protect routes

A guard decides about each request. Only a browser page load is sent to the login, where a page load is a `GET` or `HEAD` with no `Authorization` header that accepts `text/html`. Any other request without a session gets 401 with a challenge, and the role, scope, permission, step-up and actor guards behave the same. Details are in [guards](docs/guards.md).

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused.

```kotlin
val admin = auth.guards().role(ZitadelRole.of("admin"))
val read = auth.guards().scope(ZitadelScope.of("orders:read"))
val pay = auth.guards().stepUp(ZitadelAssurance(true, 300L, null))
```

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

Ktor runs only the nearest install of one plugin on a call. The plugin finds the guards of the routes above it in the route tree, and keeps no registry of paths. Install `ZitadelGuardPlugin` in a route block, above the methods. Installed in a method block such as `get { }`, it would cover that method only, so the install fails at startup. Ktor sends each call to one route, so guard every route that a path can reach.

### Frameworks

The Ktor adapter has the plugin, the authentication provider and the helpers. See [frameworks](docs/frameworks.md).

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

The provider answers like the guard: 401 without a token and 403 without the role, with the guard's headers. A refusal without a body is sent as its bare status, so a `StatusPages` handler of the application receives it.

There are two ways to read the caller today: `call.principal<ZitadelPrincipal>()` inside an `authenticate` block, and `ZitadelKtor.principal(call)` under the route plugin. Both exist and they will be unified later. `ZitadelKtor.session(call)` returns the user session of a browser call, and `ZitadelKtor.refusal(call)` returns the refusal that answered the call, for a status handler to read.

## Protect an API

`auth.resource` names one API. Its guard checks the access token of each request, and the plugin runs it like any other guard.

```kotlin
val orders =
    auth.resource(
        ZitadelResourceUrl.of("https://orders.example.com"),
        ZitadelProtectedResource.Options.scopes("orders:read"),
    )
route("/orders") {
    install(ZitadelGuardPlugin) { guard = orders.guard() }
    get { call.respondText("orders") }
}
```

On ZITADEL v4 (with `ZitadelV4Dialect`), the project ID is the audience of the tokens, so add it to the `audiences` of the resource. More: [API protection](docs/api-protection.md) and [tokens](docs/tokens.md).

## Protect an MCP server

`zitadelMcp` in `com.zitadel.auth.mcp` serves a Kotlin MCP server over streamable HTTP behind a guard, and `zitadelMcpMetadata` serves the protected resource metadata. The adapter does not yet filter tool lists, apply per-tool rules or check proofs, so [MCP](docs/mcp.md) lists its limits.

## Sessions and logout

The default session is an encrypted cookie. A [stored session](docs/sessions.md) keeps the data on the server, with `ZitadelStoredSession`. `POST /auth/logout` ends the session, and it is answered by `auth.routes()`. Back-channel logout needs stored sessions. See [logout](docs/logout.md).

## Hosted login

A hosted session is for the login that runs in the Zitadel web components on your own page. It needs no OIDC client. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`. See [web components](docs/web-components.md).

## Permissions

`auth.can` answers `true` or `false` from the roles and scopes of the token, and `auth.decide` gives the answer with its reason. For questions about actions, add your own decider. See [permission](docs/permission.md).

## Configuration

`ZitadelAuthConfig.fromEnv` reads these variables.

| Variable | Meaning |
| --- | --- |
| `ZITADEL_ISSUER` | Address of your ZITADEL instance. Required unless the hosted mode is used. |
| `ZITADEL_CLIENT_ID` | Client ID of the application. Needed for login and logout; protecting an API needs none. |
| `ZITADEL_CLIENT_SECRET` | Client secret. Leave it unset for a public client. |
| `ZITADEL_REDIRECT_URL` | Public address of the callback route. Web login only. |
| `ZITADEL_SECRET` | Seals the cookies. 32 bytes or more. Commas separate old secrets, and the first one encrypts. |
| `ZITADEL_SESSION_IDLE` | Longest time between two requests, in seconds. |
| `ZITADEL_SESSION_MAX` | Longest life of a session, in seconds. |
| `ZITADEL_URL` | Address of your ZITADEL instance. Hosted login only. |
| `ZITADEL_PROJECT_ID` | Project of the application. It selects the hosted login when `ZITADEL_CLIENT_ID` is not set. |
| `ZITADEL_PROJECT_SECRET` | Secret of the project. Hosted login only. |

`ZitadelAuthConfig.builder()` sets the same values in code. `ZitadelAuthOptions.builder()` takes the parts that replace the defaults: the HTTP transport, clock, cache, locker, session source, dialect, decider, token verifier, login hooks and more. The dialect is Nextgen (`ZitadelV5Dialect`) unless you pass `ZitadelV4Dialect` for ZITADEL v4:

```kotlin
ZitadelAuthOptions.builder().dialect(ZitadelV4Dialect()).build()
```

## Testing

Use the testkit in `com.zitadel.auth.testkit`: `ZitadelFakeIssuer` signs tokens for `ZitadelFakeUser` values, and `ZitadelFixedClock` holds the time. See [testing](docs/testing.md). Run the tests with `make test` in `packages/auth-kotlin`.

## Examples

See [web](examples/web), [API](examples/api), [hosted](examples/hosted) and [MCP](examples/mcp).

## License

MIT, see [LICENSE](LICENSE).
