# API protection

```java
ZitadelProtectedResource api = auth.resource(ZitadelResourceUrl.of("https://orders.example.com"),
        ZitadelProtectedResource.Options.scopes("orders:read"));
Filter guard = new ZitadelGuardFilter(api.guard());
```

The guard checks signature or introspection, issuer, expiry and audience, then callers, scopes and roles. Only users are callers unless you add `ZitadelPrincipalKind.SERVICE`. `api.document().toResponse()` is the protected resource metadata (RFC 9728).

`ZitadelProtectedResource.Options` also takes further audiences, a token type, a verifier, proof checkers and problem details (RFC 9457). ZITADEL v4 puts the project ID into `aud`: add it as an audience.

## Webhooks

```java
byte[] body = new ZitadelWebhookVerifier(signingKey, ZitadelClock.SYSTEM).verify(request);
```

Give `ZitadelWebhookVerifier.Options` with a `ZitadelReplayGuard` to accept each call once.

See [example](../examples/api).
