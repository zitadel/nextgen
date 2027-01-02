# API protection

```kotlin
val orders =
    auth.resource(
        ZitadelResourceUrl.of("https://orders.example.com"),
        ZitadelProtectedResource.Options(
            null,
            null,
            listOf(ZitadelScope.of("orders:read")),
            null,
            listOf(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE),
            null,
            null,
            false,
        ),
    )

routing {
    route("/orders") {
        install(ZitadelGuardPlugin) {
            guard = orders.guard()
        }
        get {
            call.respondText("orders of ${ZitadelKtor.principal(call)?.id?.value}")
        }
    }
}
```

`auth.resource(address)` takes the default options: the address of the resource as the only audience, a user as the only kind of caller, and no scope, role, proof or verifier of its own. `ZitadelProtectedResource.Options.scopes("orders:read")` requires each of the given scopes. The token type, when you name one, is checked for every token, also an opaque token that is checked by introspection: the server must name that type, and a token that does not is refused. The options are audiences, token type, scopes, roles (all of them, in the active team), callers (default: users only), verifier, proof checkers and problem details (RFC 9457), in that order. Only users are callers unless you name `ZitadelPrincipalKind.SERVICE`.

A JWT token is checked with the keys of the issuer. An opaque token is checked at the server by introspection. On ZITADEL v4 (with `ZitadelV4Dialect`), the project ID goes into `aud`, so add it to `audiences`.

`orders.document()` describes the protected resource (RFC 9728). Answer it on the well-known path of the resource with `ZitadelKtor.answer`:

```kotlin
get("/.well-known/oauth-protected-resource/orders") {
    ZitadelKtor.answer(call, orders.document().toResponse())
}
```

## Require signed requests

To accept only tokens that a stolen copy cannot use, add a checker with the `proofs` option. See [stolen token protection](stolen-token-protection.md).

## Check webhooks of ZITADEL Actions

```kotlin
val verifier = ZitadelWebhookVerifier(ZitadelSecret.of(signingKey), ZitadelClock.SYSTEM)
val body = verifier.verify(request)
```

`verify` takes a `ZitadelHttpRequest` with the `zitadel-signature` header and the body of the call, and it returns the body when the signature and the age are right. A call that fails the check is refused with `webhook_invalid`. Without a replay guard of your own, a guard in the memory of the process refuses a second delivery of the same call. With several servers, give `ZitadelWebhookVerifier.Options` a `replay` of a `ZitadelReplayGuard` over a shared cache. `replayProtection` set to `false` turns the check off. The options also take a `toleranceSeconds` (default 300), a `bodyLimit` (default 1 MiB), a `decrypter` and `keys`.

The Ktor adapter does not read the body of a webhook call for you. Read it in the route and build the `ZitadelHttpRequest` from the header and the body.

## Server metadata

The library keeps the server metadata for one hour. If a refresh fails for a short time (no connection, time limit, status 429 or 5xx), it uses the old copy, for up to 24 hours after the last good fetch, and asks again after 30 seconds. An invalid answer, such as another issuer, is an error and drops the old copy. `ZitadelDiscovery` does this.

## Signing keys during an outage

The signing keys of the server are cached, and stay in use while the server cannot be reached. A set of keys that was read is shared through the cache for 24 hours, and a known key never waits for a fetch that another request is making. After an outage of more than 24 hours the tokens of that server are refused.
