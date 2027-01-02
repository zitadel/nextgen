# API protection

```java
ZitadelProtectedResource orders = auth.resource(ZitadelResourceUrl.of("https://orders.example.com"),
        new ZitadelProtectedResource.Options(null, null, List.of(ZitadelScope.of("orders:read")), null,
                List.of(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE), null, null, true));
Filter guard = new ZitadelGuardFilter(orders.guard());
```

The options are audiences, token type, scopes, roles (all of them, in the active team), callers, verifier, proof checkers and problem details (RFC 9457). Only users are callers unless you name `SERVICE`. ZITADEL v4 (with `ZitadelV4Dialect`) puts the project ID into `aud`, so add it as an audience.

A JWT token is checked with the keys of the issuer. An opaque token is checked at the server (introspection), and a resource with a token type refuses an opaque token unless introspection names the same type. A local verifier never accepts an opaque token.

`orders.document().toResponse()` serves the protected resource metadata (RFC 9728).

## Require signed requests

To accept only tokens that a stolen copy cannot use, add a checker with the `proofs` option. See [stolen token protection](stolen-token-protection.md).

## Check webhooks of ZITADEL Actions

```java
ZitadelWebhookVerifier verifier = new ZitadelWebhookVerifier(ZitadelSecret.of(signingKey), ZitadelClock.SYSTEM);
byte[] body = verifier.verify(request);
```

`verify` checks the signature and the age. It refuses a second delivery of the same call with a guard in the memory of the process. With several servers, give `ZitadelWebhookVerifier.Options` a `ZitadelReplayGuard` of a shared cache. `replayProtection` set to false turns the check off. With a `decrypter`, a body that is not encrypted is refused.

See [example](../examples/api).

## Server metadata

The library keeps the server metadata for one hour. If a refresh fails for a short time (no connection, time limit, status 429 or 5xx), it uses the old copy, for up to 24 hours after the last good fetch, and asks again after 30 seconds. An invalid answer, such as another issuer, is an error and drops the old copy.

## Signing keys during an outage

The signing keys of the server are cached, and stay in use while the server cannot be reached. They are used for at most 24 hours after the last successful fetch, so an outage of more than 24 hours refuses all tokens with `server_unavailable`.
