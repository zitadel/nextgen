---
name: zitadel-auth-kotlin
description: Add ZITADEL login, sessions, logout, route guards, API protection and MCP server authorization to a Kotlin application with the Zitadel auth library. Use when writing Kotlin that authenticates users or checks access tokens of ZITADEL, with Ktor.
---

# Zitadel auth

## Rules

- Use JDK 21 and Ktor 3.6. The library is not published: build it with `make build` in `packages/auth-kotlin` and add the jar by file path.
- Install `ZitadelGuardPlugin` in the route block it protects, above the methods, never inside `get { }`. Set `guard` in its configuration; the plugin fails when it is missing.
- For an `authenticate` block, install `zitadel("zitadel") { guard = ... }` in the `Authentication` plugin and read the caller with `call.principal<ZitadelPrincipal>()`. Under the route plugin, read it with `ZitadelKtor.principal(call)`. Both exist and will be unified later.
- The dialect is Nextgen (v5) by default. On ZITADEL v4, pass `ZitadelV4Dialect()` with `ZitadelAuthOptions.builder().dialect(...)`.
- The Ktor adapter does not mount the login routes. Serve `/auth/login` and `/auth/callback` with `auth.login()`.
- `ZitadelMemoryStore` and the default cache and locker serve one process only. Give several processes a shared store.
- Never print tokens or secrets. Keep configuration in `.env`, and never commit it.

## Getting started

Settings come from the environment: `ZitadelAuthConfig.fromEnv(System.getenv())`. A web login needs `ZITADEL_ISSUER`, `ZITADEL_CLIENT_ID`, `ZITADEL_REDIRECT_URL`, `ZITADEL_SECRET` (32 bytes or more), `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX`. Build one `ZitadelAuth` object:

```kotlin
val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()))
```

Details: [getting started](docs/getting-started.md) and [frameworks](docs/frameworks.md).

## Login

`auth.login().start(null, options)` gives the address to redirect to and the cookies to set. `auth.login().finish(request)` completes the callback. Details: [login](docs/login.md).

## Protect routes

A guard decides about each request. Only a browser page load is sent to the login. Any other request without a session gets 401 with a challenge.

```kotlin
val api =
    ZitadelRejectOptions.of(
        ZitadelExpectation(ZitadelIssuer.of(issuer), ZitadelAudience.of(audience)),
    )

route("/admin") {
    install(ZitadelGuardPlugin) {
        guard = auth.guards().role(ZitadelRole.of("admin"), api, null)
    }
    get {
        call.respondText("hello ${ZitadelKtor.principal(call)?.id?.value}")
    }
}
```

A call without a token gets 401. A caller without the role gets 403. The guard answers with its own status and headers. A signed body over 1 MiB gets 413. A call runs the guards of every route above it, outermost first, and Ktor sends a call to one route, so guard every route that a path can reach. Details: [guards](docs/guards.md).

## Protect an API

`auth.resource` names one API. Its guard checks the access token, and the plugin runs it like any other guard: `install(ZitadelGuardPlugin) { guard = orders.guard() }`. Details: [API protection](docs/api-protection.md).

## Protect an MCP server

`zitadelMcp` in `com.zitadel.auth.mcp` guards a Kotlin MCP server over streamable HTTP. A call without a token gets 401, and a call without a needed role gets 403. The adapter does not filter tool lists, apply per-tool rules or check proofs yet. Details: [MCP](docs/mcp.md).

## Sessions and logout

The default session is an encrypted cookie. `ZitadelKtor.session(call)` returns the session of a browser call. A [stored session](docs/sessions.md) keeps the data on the server. `POST /auth/logout` ends the session. Details: [logout](docs/logout.md).

## Hosted login

A hosted session runs the ZITADEL web components on your own page and needs no OIDC client. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET` instead of a client ID. Details: [web components](docs/web-components.md).

## Permissions

`auth.can` answers `true` or `false` from the roles and scopes of the token. For questions about actions, give your own `ZitadelDecider` in the `decider` option. Details: [permission](docs/permission.md).

## Errors

Failures are `ZitadelAuthException`s with an error code, such as `config_invalid`, `token_invalid` or `login_required`. In Ktor, `ZitadelKtor.refusal(call)` returns the refusal of a guard. Details: [errors](docs/errors.md).

## Testing

`ZitadelFakeIssuer` is a login server inside the test process. It signs real tokens. `make test` runs the unit tests. Details: [testing](docs/testing.md).
