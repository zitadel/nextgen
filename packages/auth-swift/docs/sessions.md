# Sessions

A session source keeps the session between requests. The default keeps it sealed in a cookie (`ZitadelCookieSession`), in chunks if it is long. A session without a refresh token ends with its token.

## Keep sessions on the server

Use a stored session when the cookie must stay small, or when logout must end the session at once.

```swift
let config = try ZitadelAuthConfig.fromEnv()
let store = ZitadelStoredSession(
    store: ZitadelMemoryStore(), sealer: try ZitadelSealer(config.secrets ?? []),
    lifetime: config.lifetime ?? ZitadelLifetime(idleSeconds: 3600, maxSeconds: 86_400))
let auth = try ZitadelAuth(config, options: ZitadelAuthOptions(sessionSource: store))
```

`ZitadelMemoryStore` holds the sessions of one process. The memory store keeps at most 100 records per user and 100000 in total; when a limit is reached, the oldest record is dropped. For more processes, write a `ZitadelUserSessionStore` and test it with `zitadelUserSessionStoreContract`.

## Use the session of the web components

`ZitadelHostedSession` asks ZITADEL who the user is. See [web-components.md](web-components.md).

## Renewal

The library renews the access token before it expires. It renews once for parallel requests of one session. Use `auth.middleware()` to load and renew a session in your own handler. When the server cannot renew the token, the stored tokens and the cookie stay as they were, so that a later request renews again. It also ends the cookie of a session that the server refuses.

```swift
return try await auth.middleware().handle(request) { _, caller in
    ZitadelHttpResponse(status: 200, body: Data((caller.session?.userId.value ?? "nobody").utf8))
}
```

The cookie, record and sealed value formats are those of the other libraries.
