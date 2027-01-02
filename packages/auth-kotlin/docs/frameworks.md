# Frameworks

The Kotlin library has two adapters. The Ktor adapter is in the `com.zitadel.auth.ktor` package of the `core` artifact, and the MCP adapter is in the `com.zitadel.auth.mcp` package of the `mcp` artifact. Ktor is `compileOnly` in `core`, so your application brings it.

## Ktor

`com.zitadel.auth.ktor` has three parts. `ZitadelGuardPlugin` is a route plugin that runs a guard before the handler of a route. `zitadel(name) { }` installs the authentication provider of `Authentication`, so that an `authenticate` block is guarded. `ZitadelKtor` reads the caller of a call, its session and the refusal of a guard, and answers a response of the library.

```kotlin
val api = ZitadelRejectOptions.of(ZitadelExpectation(ZitadelIssuer.of(issuer), ZitadelAudience.of(audience)))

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

The plugin is installed in a route block, above the methods. Installed in a method block such as `get { }`, it would cover only that method, so the install fails at start. The provider is installed with the `Authentication` plugin, and the `authenticate` block names it:

```kotlin
install(Authentication) {
    zitadel("zitadel") {
        guard = auth.guards().role(ZitadelRole.of("admin"), api, null)
    }
}
routing {
    authenticate("zitadel") {
        get("/api") {
            val caller = call.principal<ZitadelPrincipal>()
        }
    }
}
```

The adapter sets the status, the headers and the body of a refusal or a redirect. It does not add the `Authentication` plugin; the application brings `ktor-server-auth` 3.6 when it uses `authenticate`. With `authenticate(name, optional = true)`, a request without a token is served as an anonymous caller, but a bad token gets 401 and a failure of ZITADEL gets its status, such as 503; the optional route does not serve them. Details are in [guards](guards.md).

## MCP

`com.zitadel.auth.mcp` has `Application.zitadelMcp`, which serves a Kotlin MCP server over streamable HTTP behind a guard, and `Route.zitadelMcpMetadata`, which serves the protected resource metadata of the server. Its limits are in [MCP](mcp.md).

## Servlet and Jakarta REST

The Kotlin library has no Servlet or Jakarta REST adapter, so the Java adapters and their filters do not exist here. Use the Ktor adapter, or the Java library for a servlet or Jakarta REST application.
