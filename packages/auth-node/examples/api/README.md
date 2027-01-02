# api

An API that accepts access tokens with the role admin. Send a token in the Authorization header to http://localhost:3001/orders.

Start the mock login server in this folder. It takes port 8080, the same port that `make serve` of the web program takes, so stop one before you start the other:

```sh
docker run --rm -d --name zitadel-mock -p 127.0.0.1:8080:8080 \
  -e JSON_CONFIG_PATH=/config.json \
  -v "$PWD/../web/mock.json:/config.json:ro" \
  ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5
```

Copy `.env.example` to `.env` and set the values. The sample values are in [the page of the examples](../README.md). Then build the library and start the program:

```sh
pnpm install
pnpm turbo run build --filter=@zitadel/auth
pnpm start
```

The program reads `.env` with `node --env-file-if-exists`, so the values can also come from the environment. Do not commit `.env`.

Set `API_AUDIENCE` when the audience of your tokens is not the address of this program, for example to the ID of your Zitadel project. When it is unset or empty, the audience is the address http://localhost:3001. The sample `.env` of the examples sets it to `web-example`, because the mock server signs its tokens for that client.

## How it is secured

- `ZitadelAuth` reads the settings from the environment.
- `auth.resource` in `src/main.ts` describes this API with the role `admin`.
- `wrap` and `orders.guard()` check the token before the handler runs. The handler answers with the caller of the token.
- The refusals are the library defaults: a missing or invalid token gets 401 with `WWW-Authenticate`, and a token without the role gets 403.
- `orders.document` serves the protected resource metadata at `/.well-known/oauth-protected-resource`, and the 401 answer points to it.

## Try it

With the mock server and the program running, and `TOKEN` set as [the web example](../web/README.md) describes:

```sh
curl -i http://localhost:3001/orders
curl -i -H "Authorization: Bearer not-a-token" http://localhost:3001/orders
curl -i http://localhost:3001/.well-known/oauth-protected-resource
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders
curl -i http://localhost:3001/unknown
```

Expected: the first call answers 401 with `WWW-Authenticate`, the second answers 401 with `error="invalid_token"`, the third answers 200 with the JSON metadata, the fourth answers 200 with the body `Orders of ada`, and the fifth answers 404. A valid token of a user without the role `admin` gets 403.
