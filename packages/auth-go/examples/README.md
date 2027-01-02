# Try the Go library

You need Go 1.27 and Docker. There are four programs: a web app (port 3000), an API (port 3001), an MCP server (port 3002) and a web app with the hosted login (port 3000). This page covers the web app and the API.

## Start the mock login server

Run this command in this folder:

```sh
docker run --rm -d --name zitadel-mock -p 127.0.0.1:8080:8080 \
  -e JSON_CONFIG_PATH=/config.json \
  -v "$PWD/../spec/testdata/config.json:/config.json:ro" \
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

Put the values of your application into the same names, and set these things in Zitadel (tested with v4.2.0, which also needs `auth.WithDialect(dialect.NewV4())` in the program):

- The application is a web application with the grant types "authorization code" and "refresh token".
- Its redirect URI is `http://localhost:3000/auth/callback`, and its post-logout URI is `http://localhost:3000/auth/logout/callback`. For `http` addresses, turn on the development mode of the application.
- Its access token type is JWT, and "user roles in the access token" is on.
- The project has the role `admin`, and your user has a grant with that role. Without the role, the API refuses you.
- `API_AUDIENCE` is the ID of the project.

## Run the programs

Start each program in its own terminal, in this folder:

```sh
set -a; . ./.env; set +a
GOWORK=off go run ./web    # or ./api
```

## Log in

Open <http://localhost:3000> in a browser. The mock server shows a form: type `ada` and press Sign-in, and the page says `Hello ada`. The web program has no page that shows a token. Get a token with the client credentials grant of the mock, as [the web example](../examples/web/README.md) does, and put it into a variable:

```sh
TOKEN=paste-the-token-here
```

## Call the API

```sh
curl -i http://localhost:3001/orders                                      # 401
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders    # Orders of ada
```

## The MCP server

The program `mcp` is the to-do list as an MCP server, protected by scopes. Follow [the MCP example](mcp/README.md). It uses a ZITADEL instance, not the mock login server of this page. The page [docs/mcp.md](../docs/mcp.md) shows how to secure an MCP server.

## Stop

Press Ctrl+C in each terminal, then run `docker stop zitadel-mock`.

Each folder also has its own `README.md` and `.env.example`. The web application for Gin is in [`../gin/examples/web`](../gin/examples/web/README.md). Run `make serve` there.

The program `hosted` is for the hosted login of the next version of Zitadel. It needs a server of that version, not the mock server. See [its page](hosted/README.md).
