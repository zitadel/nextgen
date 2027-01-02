# Sessions

A guard that lets a browser through puts its session on the call. `ZitadelKtor.session(call)` returns that session, or `null` for a caller with a token and for a call that no guard let through. By default the session lives in encrypted cookies, in the same format as the other Zitadel auth libraries.

```kotlin
get("/profile") {
    val session = ZitadelKtor.session(call)
    call.respondText(session?.userId()?.value ?: "anonymous")
}
```

## Keep sessions on the server

The tokens stay on your server and the cookie holds only an ID. Use a stored session when the cookie must stay small, or when logout must end the session at once. Back-channel logout needs this. `ZitadelStoredSession` takes the store, a sealer of the secrets, a `ZitadelLifetime` and the clock:

```kotlin
val store = ZitadelMemoryStore()
val source =
    ZitadelStoredSession(
        store,
        ZitadelSealer(listOf(ZitadelSecret.of(secret))),
        ZitadelLifetime(idleSeconds, maxSeconds),
        ZitadelClock.SYSTEM,
        true,
    )
val auth =
    ZitadelAuth(
        ZitadelAuthConfig.fromEnv(System.getenv()),
        ZitadelAuthOptions.builder().sessionSource(source).build(),
    )
```

`ZitadelMemoryStore` is for one process. It keeps at most 100 records per user and 100000 in total; when a limit is reached, the oldest record is dropped. A store of your own implements `ZitadelUserSessionStore`, and it implements `ZitadelSessionIndex` as well when it must end the sessions of a user. Check yours with `ZitadelUserSessionStoreContract.verify(store)`.

## Use the session of the web components

In the hosted mode, `auth.me(session)` reads the data of the user from ZITADEL for the session that the guard found. It returns `null` for a `null` session. See [web components](web-components.md).

```kotlin
get("/me") {
    val me = auth.me(ZitadelKtor.session(call))
    call.respondText(me?.toString() ?: "anonymous")
}
```

## Renewal

`session.accessToken()` returns the access token that the session holds. It throws `login_required` when the session holds no token, and it throws the stored failure, or `try_again`, when the token has expired. It does not renew the token itself.

`auth.tokens().accessTokenFor(session, resource)` gets a token for another API that the login asked for. It returns a new session with that token, so save the returned session. See [tokens](tokens.md).
