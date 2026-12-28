# API protection

```java
ZitadelProtectedResource orders = auth.resource(ZitadelResourceUrl.of("https://orders.example.com"),
        new ZitadelProtectedResource.Options(null, null, List.of(ZitadelScope.of("orders:read")), null,
                List.of(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE), null, null, true));
Filter guard = new ZitadelGuardFilter(orders.guard());
```

The options are audiences, token type, scopes, roles, callers, verifier, proof checkers and problem details (RFC 9457). Only users are callers unless you name `SERVICE`. ZITADEL v4 puts the project ID into `aud`, so add it as an audience.

A JWT token is checked with the keys of the issuer. An opaque token is checked at the server (introspection).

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
