# api

An HTTP API that accepts access tokens with the role `admin`, on `tower` and `hyper` without a web framework. Send a token in the `Authorization` header to http://localhost:3001/orders.

Copy `.env.example` to `.env` and set the values. Then load the file into the environment and start the program in this folder:

```sh
set -a; . ./.env; set +a
cargo run
```

Set `API_AUDIENCE` when the audience of your tokens is not the address of this program, for example to the ID of your Zitadel project. When it is empty or unset, the program accepts the address of this program as the audience.

## How it is secured

- The guard checks the signature, issuer, audience and expiry of each access token with the keys of the server.
- `resource.roles` with `admin` also requires the role `admin`.
- The program publishes its protected resource metadata at `/.well-known/oauth-protected-resource`, and a refusal points to it.

## Try it

[The page of the examples](../README.md) starts a mock login server and shows how to get a token. Put the token into `TOKEN`. With `API_AUDIENCE=web-example`, which the mock uses, the expected answers are:

```sh
curl -i http://localhost:3001/orders                                      # 401, WWW-Authenticate
curl -i -H "Authorization: Bearer not-a-token" http://localhost:3001/orders   # 401, invalid_token
curl -i http://localhost:3001/.well-known/oauth-protected-resource        # 200, metadata
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders    # 200, Orders of ada
```

A valid token without the role `admin` gets 403.
