# api

An API that accepts access tokens with the role admin. Send a token in the Authorization header to http://localhost:3001/orders.

Copy `.env.example` to `.env` and set the values. Then load the file into the environment and start the program:

```sh
set -a; . ./.env; set +a
swift run --package-path .. api
```

Set `API_AUDIENCE` when the audience of your tokens is not the address of this program, for example to the ID of your Zitadel project. With the mock server of [the page of the examples](../README.md), set it to `web-example`, because the mock signs tokens for `web-example`. When it is unset or empty, the program passes no audience.

## Routes

| Path | Guard | Answer |
| --- | --- | --- |
| `GET /orders` | bearer token with the role `admin` | `Orders of <id>` as text, with a trailing newline. |
| `GET /.well-known/oauth-protected-resource` | public | The RFC 9728 metadata of the API. |

Every other path answers 404. A refusal is the one of the library: 401 with a `WWW-Authenticate` challenge, and 403 for a token without the role.

## How it is secured

- The guard checks the signature, issuer, audience and expiry of each access token with the keys of the server.
- `roles: [try ZitadelRole("admin")]` also requires the role `admin`.
- The program publishes its protected resource metadata, and a refusal points to it.

## Try it

[The page of the examples](../README.md) starts a mock login server. Get a token with the client credentials grant of the mock, as [the web example](../web/README.md) does, and put it into `TOKEN`.

```sh
curl -i http://localhost:3001/orders                                      # 401
curl -i -H "Authorization: Bearer not-a-token" http://localhost:3001/orders   # 401, invalid_token
curl -i http://localhost:3001/.well-known/oauth-protected-resource        # 200
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders    # 200, Orders of ada
```

A valid token without the role `admin` gets 403.
