# Tokens

## A token for a job

```swift
let source = auth.tokens.service(resource: try ZitadelResourceUrl("https://orders.example.com"))
let token = try await source.token()
var call = ZitadelHttpRequest(url: "https://orders.example.com/orders")
call.headers.set("authorization", "Bearer \(token.reveal())")
```

The source caches the token and renews it before it expires. A `ZitadelSecret` never prints; only `reveal()` gives the text.

## A service account with a key file

```swift
let signer = try ZitadelKeyFileSigner(String(contentsOfFile: "key.json", encoding: .utf8))
let source = try auth.tokens.assertion(
    subject: signer.subject, signer: signer, scopes: [ZitadelScope("openid")])
print(try await source.token().reveal().count)
```

## A token for one more API

A login asks for `openid` and `offline_access`, which gives a refresh token. If you set `scopes` in the configuration, your list replaces `offline_access`, so name it there to keep the refresh token.

`auth.tokens.accessTokenFor(session, resource:)` returns a session that also holds a token for the resource (RFC 8707). Save that session, and read the token with `session.accessToken(for:)`. ZITADEL v4 ignores the resource. The resource must be one of `resources` of the login, or the call fails with `config_invalid`. A new token without the resource fails with `token_invalid`. The error is then a `ZitadelResourceTokenError`: save its `session`, because the server rotated the refresh token.

ZITADEL v5 grants each API with a login of its own. For a resource without a grant, the call fails with `login_required`. Send the browser to its `loginURL`, which is `/auth/login?resource=…`. ZITADEL does not support this yet. Support is coming in a future release.

## Revoke a token

`auth.tokens.revoke(token)` cancels an access or refresh token (RFC 7009). The token sources give it no more, and the service token is removed from the cache.
