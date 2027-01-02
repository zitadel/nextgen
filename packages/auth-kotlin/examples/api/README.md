# api

An API that accepts Zitadel access tokens with the role `admin`. Send a token in the `Authorization` header to http://localhost:3001/orders.

Copy `.env.example` to `.env` and set the values. Then start the program:

```sh
make serve
```

Set `API_AUDIENCE` when the audience of your tokens is not the address of this program, for example to the ID of your Zitadel project.

## How it is secured

- The guard checks the signature, issuer, audience and expiry of each access token with the keys of the server.
- The resource options in `Api.kt` list the role `admin`, so a token without that role gets 403.
- The program publishes its protected resource metadata at `/.well-known/oauth-protected-resource`, and a refusal points to it.

## Try it

[The page of the examples](../README.md) starts a mock login server and shows how to get a token. Put the token into `TOKEN`.

```sh
curl -i http://localhost:3001/orders                                      # 401
curl -i -H "Authorization: Bearer not-a-token" http://localhost:3001/orders   # 401, invalid_token
curl -i http://localhost:3001/.well-known/oauth-protected-resource        # 200
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders    # 200
```

A valid token without the role `admin` gets 403.

## Use ZITADEL v4

The examples use the library's default dialect, which is ZITADEL v5 (Nextgen). To use ZITADEL v4.2.0 (tested), pass the V4 dialect in the program. In `Api.kt`, build the instance with the dialect:

```kotlin
val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()), ZitadelAuthOptions.builder().dialect(ZitadelV4Dialect()).build())
```

The classes are `com.zitadel.auth.auth.ZitadelAuthOptions` and `com.zitadel.auth.dialect.ZitadelV4Dialect`.
