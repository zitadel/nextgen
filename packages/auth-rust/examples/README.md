# Try the Rust library

You need Rust and Docker. These programs use only `zitadel-auth`, on `tower` and `hyper`. For a framework, see the [axum example](../axum/examples/web) or the [Actix Web example](../actix/examples/web). The Poem and Salvo adapters have their own programs, `examples/poem.rs` and `examples/salvo.rs`, run with `cargo run --example poem --all-features`. This page shows two programs: a web application (port 3000) and an API (port 3001). The [MCP server](mcp/README.md) and the [hosted login](hosted/README.md) have their own pages.

## Start the mock login server

Run this command in this folder:

```sh
docker run --rm -d --name zitadel-mock -p 127.0.0.1:8080:8080 \
  -e JSON_CONFIG_PATH=/config.json \
  -v "$PWD/../spec/navikt/config.json:/config.json:ro" \
  ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5
```

## Write the configuration

Make a file `.env` in this folder with these lines. The values are test values for the mock server.

```sh
ZITADEL_ISSUER=http://localhost:8080/zitadel
ZITADEL_CLIENT_ID=test-client
ZITADEL_CLIENT_SECRET=test-client-secret
ZITADEL_REDIRECT_URL=http://localhost:3000/auth/callback
ZITADEL_SECRET=0123456789abcdef0123456789abcdef
ZITADEL_SESSION_IDLE=3600
ZITADEL_SESSION_MAX=86400
API_AUDIENCE=https://orders.example.com
```

For a real Zitadel, put the values of your application into the same names. `API_AUDIENCE` is then the ID of your project. Do not commit `.env`.

## Run the programs

Start each program in its own terminal, in this folder:

```sh
set -a; . ./.env; set +a
cargo run -p zitadel-auth-example-web   # or -api
```

## Log in

Open <http://localhost:3000> in a browser. The mock server logs you in as `ada` without a form, and the page says `Hello ada`. The page <http://localhost:3000/token> shows your access token. Put it into a variable:

```sh
TOKEN=paste-the-token-here
```

## Call the API

```sh
curl -i http://localhost:3001/orders                                      # 401
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders    # Orders of ada
```

## Stop

## Secure an MCP server

The MCP server protects a to-do list with a scope for each tool. It does not use the mock login server above. It needs a ZITADEL instance and the variables of its `.env.example`. See [mcp](mcp/README.md) and the [guide](../docs/mcp.md).

## Stop

Press Ctrl+C in each terminal, then run `docker stop zitadel-mock`.
