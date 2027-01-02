# Tokens

## A token for a job

```kotlin
val job = auth.tokens().service()
val token = job.token()
val api =
    ZitadelAuthorizedClient(
        job,
        ZitadelJdkHttp(HttpClient.newHttpClient()),
        null,
        listOf("https://orders.example.com"),
    )
```

`service()` is a client-credentials token for the application. The source caches the token in memory and, when the application has a sealer, in the shared cache. It fetches the token again thirty seconds before it expires, and concurrent callers wait for one fetch. `token()` returns the cached token. The client adds the token only for the listed origins, and a request to another origin is sent without it. A client with no origins allows the origin of the first request. The library keeps at most 256 service token sources in memory, one for each set of scopes and resources; the least recently used source is dropped for a new one.

`service(scopes, resource, projects, credential)` asks for a token of one API, with the scopes and the projects of that API. The credential is a `ZitadelSecretCredential`, a `ZitadelSignedCredential` (`private_key_jwt`) or your own `ZitadelCredential`.

Tokens and secrets print as redacted. `reveal()` gives the value of a `ZitadelSecret` or of an access token.

## A service account with a key file

```kotlin
val robot =
    auth.tokens().assertion(
        "robot-user-id",
        ZitadelKeyFileSigner.of(keyFileJson),
        null,
        null,
        null,
    )
```

`assertion` takes the subject of the JWT bearer assertion, a non-empty user ID. The signer and the issuer are required, or the call is refused with `config_invalid` for the field `assertion`. The token is cached per signer and subject, so a token of one signer is never given to another.

## A token for one more API

A login asks for `openid` and `offline_access`, which gives a refresh token. If you set `scopes` in the configuration, your list replaces `offline_access`, so name it there to keep the refresh token:

```kotlin
val config =
    ZitadelAuthConfig.builder()
        .issuer("https://zitadel.example.com")
        .clientId("app")
        .scopes(listOf(ZitadelScope.of("openid"), ZitadelScope.of("offline_access")))
        .build()
```

`auth.tokens().accessTokenFor(session, resource)` returns a session that also holds a token for the resource (RFC 8707). Save that session. The resource must be one of the `resources` of the login, or the call fails with `config_invalid`. ZITADEL v4 ignores the resource, so name its project in `projects`. A `ZitadelResourceTokenException` carries the session with the rotated refresh token, so save that session as well.

## Revoke a token

`auth.tokens().revoke(token)` cancels an access or refresh token (RFC 7009). It takes a `ZitadelSecret`. The token sources give it no more, and a service token is removed from the cache. A failure at the server is thrown after the local removal.
