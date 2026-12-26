# Try the Go library

You need Go 1.27 and Docker. There are three programs: a web app (port 3000), an API (port 3001) and an MCP server (port 3002).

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

Do not commit `.env`.

### A real Zitadel

Put the values of your application into the same names, and set these things in Zitadel (tested with v4.2.0):

- The application is a web application with the grant types "authorization code" and "refresh token".
- Its redirect URI is `http://localhost:3000/auth/callback`, and its post-logout URI is `http://localhost:3000/auth/logout/callback`. For `http` addresses, turn on the development mode of the application.
- Its access token type is JWT, and "user roles in the access token" is on.
- The project has the role `admin`, and your user has a grant with that role. Without the role, the API and the tool `whoami` refuse you.
- `API_AUDIENCE` is the ID of the project.

## Run the programs

Start each program in its own terminal, in this folder:

```sh
set -a; . ./.env; set +a
GOWORK=off go run ./web    # or ./api, or ./mcp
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

The answer has a header `Mcp-Session-Id`. Call the tool `whoami` with it:

```sh
curl http://localhost:3002/mcp \
  -H "Authorization: Bearer $TOKEN" -H "Mcp-Session-Id: paste-the-id-here" \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"whoami","arguments":{}}}'
```

## Stop

Press Ctrl+C in each terminal, then run `docker stop zitadel-mock`.

Each folder also has its own `README.md` and `.env.example`.
