# API protection

```swift
let orders = try auth.resource(
    ZitadelResourceUrl("https://orders.example.com"),
    options: ZitadelProtectedResourceOptions(
        scopes: [ZitadelScope("orders:read")], callers: [.user, .service], problemDetails: true))

return await orders.wrap(request) { _, caller in
    ZitadelHttpResponse(status: 200, body: Data((caller.principal?.id.value ?? "").utf8))
}
```

`resource` accepts bearer tokens for one address. A JWT token is checked with the keys of the issuer. An opaque token is checked at the server (introspection), which needs a client secret. `audiences` replaces the resource address as the accepted audience; ZITADEL v4 puts the project ID into `aud`. Set `callers` to let services in.

`orders.document` holds the protected resource metadata (RFC 9728).

## Require signed requests

To accept only tokens that a stolen copy cannot use, add a checker with `proofs`. See [stolen token protection](stolen-token-protection.md).

## Check webhooks of ZITADEL Actions

```swift
let verifier = try ZitadelWebhookVerifier(
    ZitadelSecret(ProcessInfo.processInfo.environment["ZITADEL_SIGNING_KEY"] ?? ""),
    replay: ZitadelReplayGuard(auth.cache))
let body = try await verifier.verify(request)
```

`verify` checks the signature and the age. It refuses a second delivery of the same call with a guard in the memory of the process. With several servers, pass `replay` with a shared cache. `replayProtection: false` turns the check off. With a `decrypter`, a body that is not encrypted is refused.

## Server metadata

The library keeps the server metadata for one hour. If a refresh fails for a short time (no connection, time limit, status 429 or 5xx), it uses the old copy, for up to seven days after the last good fetch, and asks again after 30 seconds. An invalid answer, such as another issuer, is an error and drops the old copy.
