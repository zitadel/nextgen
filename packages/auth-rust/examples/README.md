# Try the Rust library

You need Rust and Docker. These programs use only `zitadel-auth`, on `tower` and `hyper`. For a framework, see the examples of [axum](../axum), [Actix Web](../actix), [Warp](../warp), [Rocket](../rocket), [Poem](../poem) and [Salvo](../salvo). There are three programs: a web application (port 3000), an API (port 3001) and an MCP server (port 3002). This page covers the web application and the API. The [MCP server](mcp/README.md) and the [hosted login](hosted/README.md) have their own pages.

## Start the mock login server

Run this command in this folder:

```sh
docker run --rm -d --name zitadel-mock -p 127.0.0.1:8080:8080 \
  -e JSON_CONFIG_PATH=/config.json \
  -v "$PWD/web/mock.json:/config.json:ro" \
  ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5
```

## Write the configuration

Make a file `.env` in this folder with these lines. The values are test values for the mock server.

```sh
ZITADEL_ISSUER=http://localhost:8080/zitadel
ZITADEL_CLIENT_ID=web-example
ZITADEL_CLIENT_SECRET=demo-secret
ZITADEL_REDIRECT_URL=http://localhost:3000/auth/callback
ZITADEL_SECRET=0123456789abcdef0123456789abcdef
ZITADEL_SESSION_IDLE=3600
ZITADEL_SESSION_MAX=86400
API_AUDIENCE=web-example
```

Do not commit `.env`.

### A real Zitadel

Put the values of your application into the same names, and set these things in Zitadel (tested with v4.2.0, which also needs `.dialect(ZitadelV4Dialect)` on the `ZitadelAuth` builder in the program):

- The application is a web application with the grant types "authorization code" and "refresh token".
- Its redirect URI is `http://localhost:3000/auth/callback`, and its post-logout URI is `http://localhost:3000/auth/logout/callback`. For `http` addresses, turn on the development mode of the application.
- Its access token type is JWT, and "user roles in the access token" is on.
- The project has the role `admin`, and your user has a grant with that role. Without the role, the API refuses you.
- `API_AUDIENCE` is the ID of the project.

## Run the programs

Start each program in its own terminal, in this folder:

```sh
set -a; . ./.env; set +a
cargo run -p zitadel-auth-example-web   # or zitadel-auth-example-api
```

The `make serve` target of [the web example](web/README.md) starts its own mock login server on port 8080, so stop the one above first when you use it.

## Log in

Open <http://localhost:3000> in a browser. The mock shows a form: type `ada` and press Sign-in, and the page says `Hello ada.`. The web program has no page that shows a token. Get a token with the client credentials grant of the mock, as [the web example](web/README.md) does, and put it into a variable:

```sh
TOKEN=paste-the-access-token-here
```

## Call the API

```sh
curl -i http://localhost:3001/orders                                      # 401
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders    # 200, Orders of ada
```

## Secure an MCP server

The MCP server protects a to-do list with a scope for each tool, on port 3002. It does not use the mock login server above. It needs a ZITADEL instance and the variables of its `.env.example`. See [mcp](mcp/README.md) and the [guide](../docs/mcp.md).

## Stop

Press Ctrl+C in each terminal, then run `docker stop zitadel-mock`.
