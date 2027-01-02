# Testing

The package `com.zitadel.auth.testkit` has fakes that need no server.

```kotlin
val clock = ZitadelFixedClock(1_800_000_000L)
val issuer = ZitadelFakeIssuer("https://zitadel.example.com", clock)
val user = ZitadelFakeUser("ada", "acme", listOf("admin"), emptyList(), true)
val token = issuer.token(user, "https://orders.example.com")
```

`ZitadelFixedClock` holds the time, and `advance(by)` moves it. `ZitadelFakeUser` has an ID, a team, roles, scopes, a flag for a second factor and a flag for a service. `withRole`, `withScope`, `inTeam`, `withMfa` and `asService` return a copy. `ZitadelFakeIssuer` signs real tokens for the users, and it is also a `ZitadelHttp`, so it is given as the `http` option: `ZitadelAuthOptions.builder().http(issuer).build()`. `ZitadelScriptedTransport` answers with the responses that you queue.

The contract objects check your own implementations. Each has a `verify` function that takes the implementation, for example `ZitadelCacheContract.verify(cache)`, `ZitadelGuardContract.verify(guard)` and `ZitadelDialectContract.verify(dialect)`. See [own implementations](own-implementations.md).

## The tests of this package

- `make test` in `packages/auth-kotlin` runs the unit tests and the checks of the Gradle build.
- `make lint` runs `ktfmtCheck` and `detekt`.
- `make build` builds the jars without running the tests.
