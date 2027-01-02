# api

An API that accepts access tokens with the role `admin`. Send a token in the Authorization header to http://localhost:3001/orders.

Copy `.env.example` to `.env` and set the values. Then start the program:

```sh
make serve
```

Set `API_AUDIENCE` when the audience of your tokens is not the address of this program, for example to the ID of your Zitadel project. When it is not set, the default audience of the resource applies.

## How it is secured

- The guard checks the signature, issuer, audience and expiry of each access token with the keys of the server.
- The resource requires the role `admin`, and a token without it gets 403.
- The program publishes its protected resource metadata at `/.well-known/oauth-protected-resource`, and a refusal points to it.

## Try it

[The page of the examples](../README.md) describes the mock login server and how to get a token from it. The mock's tokens carry the audience `web-example`, so set `API_AUDIENCE=web-example` in `.env` to call this API with them. Put the token into `TOKEN`.

```sh
curl -i http://localhost:3001/orders                                      # 401
curl -i -H "Authorization: Bearer not-a-token" http://localhost:3001/orders   # 401, invalid_token
curl -i http://localhost:3001/.well-known/oauth-protected-resource        # 200
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders    # 200
```

A valid token without the role `admin` gets 403.

## Use ZITADEL v4

The examples follow the library's default dialect, which is the Nextgen one. To use ZITADEL v4.2.0 (tested), pass the V4 dialect to the library in the program, in `Api.java`:

```java
ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()),
        ZitadelAuthOptions.builder().dialect(new ZitadelV4Dialect()).build());
```

The classes are `com.zitadel.auth.ZitadelAuthOptions` and `com.zitadel.auth.dialect.ZitadelV4Dialect`. Also set `API_AUDIENCE` to the ID of the project, and use a ZITADEL instance that has the role `admin` on that project.
