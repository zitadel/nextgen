# API protection

```swift
let api = try auth.resource(ZitadelResourceUrl("https://api.example.com"))
```

`resource` accepts bearer tokens for one address. Signed tokens are checked locally, opaque ones by introspection, which needs a client secret. `audiences` adds to the resource address; ZITADEL v4 puts the project ID into `aud`. Set `callers` to let services in.

## Webhooks

`ZitadelWebhookVerifier.verify(request)` returns the body of a signed, and possibly encrypted, webhook. It needs a cache that all servers share.

## Signed requests

`ZitadelHttpSignatureChecker` checks HTTP message signatures (RFC 9421). It refuses one past `expires` and a repeated one.
