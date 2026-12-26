# Try the Rust library

You need Rust and Docker. There are three programs: a web application (port 3000), an API (port 3001) and an MCP server (port 3002).

## Start the mock login server

Run this command in this folder:

```sh
docker run --rm -d --name zitadel-mock -p 127.0.0.1:8080:8080 \
  -e JSON_CONFIG_PATH=/config.json \
  -v "$PWD/../../auth-testdata/navikt/config.json:/config.json:ro" \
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
cargo run -p zitadel-auth-example-web   # or -api, or -mcp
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

## Call the MCP server

```sh
curl -i http://localhost:3002/mcp \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"1"}}}'
```

The answer has a header `Mcp-Session-Id`. First tell the server that you are ready, then call the tool `whoami`:

```sh
SESSION=paste-the-id-here
curl http://localhost:3002/mcp \
  -H "Authorization: Bearer $TOKEN" -H "Mcp-Session-Id: $SESSION" \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","method":"notifications/initialized"}'
curl http://localhost:3002/mcp \
  -H "Authorization: Bearer $TOKEN" -H "Mcp-Session-Id: $SESSION" \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"whoami","arguments":{}}}'
```

## Stop

Press Ctrl+C in each terminal, then run `docker stop zitadel-mock`.
