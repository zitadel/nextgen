---
name: zitadel-auth-kotlin
description: Protect Ktor routes with ZITADEL guards and read the caller in a Kotlin application with the Zitadel auth library. Use when writing Kotlin that checks ZITADEL access tokens or logs users in with Ktor.
---

# Zitadel auth with Ktor

## Rules

- Use JDK 21 and Ktor 3.6. The library is not published: build it with `make build` in `packages/auth-kotlin` and add the jar by file path.
- Install `ZitadelGuardPlugin` in the route block it protects, above the methods, never inside `get { }`. Set `guard` in its configuration; the plugin fails when it is missing.
- For an `authenticate` block, install `zitadel("zitadel") { guard = ... }` in the `Authentication` plugin and read the caller with `call.principal<ZitadelPrincipal>()`.
- Read the caller with `ZitadelKtor.principal(call)` after a guard lets the call through. Never print tokens or secrets.
- Keep configuration in `.env`, and never commit it.

## Protect a route

```kotlin
val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()))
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

A call without a token gets 401. A caller without the role gets 403. The guard answers with its own status and headers. A signed body over 1 MiB gets 413.

## Nested routes

A call runs the guards of every route above it, outermost first. Each guard runs once per call. Ktor sends a call to one route, so guard every route that a path can reach.

## Limits

- The adapter reads a Ktor internal receive API. A Ktor upgrade can break it, so test the adapter after each upgrade.
- A guard that returns headers with a proceed, such as a DPoP nonce, has no test yet.
- The MCP adapter (`com.zitadel.auth.mcp`) does not filter lists or apply per-item rules, and it does not check proofs. Use `packages/auth-java` when those are needed.
