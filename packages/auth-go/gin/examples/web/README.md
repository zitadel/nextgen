# web

A Gin application that shows the whole protection surface of `ginauth`: sign-in, sign-out, a signed-in page, an admin page that needs a role, an API that takes a bearer token with a scope, an upload with a body limit, and an error handler that answers refusals in the app's own style.

You need Go 1.27, Docker and `make`. The ports 3000 and 8080 must be free.

## Run it

Run these commands in this folder:

```sh
make serve
```

It starts the mock login server with `compose.yaml` and `mock.json`, then the application on http://localhost:3000. Press Ctrl+C to stop both.

To try the pages, open http://localhost:3000. You are sent to the login page of the mock. Type a name such as `ada` and leave the second field empty. The page then says `Hello ada` and links to the admin page. The admin page answers 403 for this user, because the mock gives the admin role only to the service token described below. Select "Log out" to end the session.

To try the API, get a token from the mock and send it as a bearer token:

```sh
TOKEN=$(curl -s -d grant_type=client_credentials -d client_id=web-example -d client_secret=demo-secret http://localhost:8080/zitadel/token | sed -n 's/.*"access_token" *: *"\([^"]*\)".*/\1/p')
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/orders
```

The token has the scope `todos:read` and is accepted, so the API answers 200 with `{"orders":[]}`. Without a token the API answers 401 with a `WWW-Authenticate` header that names the scope.

## Run it with your own Zitadel application

Copy `.env.example` to `.env` and set the values. Its redirect URI is `http://localhost:3000/auth/callback`, and its post-logout URI is `http://localhost:3000/auth/logout/callback`. Then run these commands:

```sh
set -a; . ./.env; set +a
GOWORK=off go run .
```

Your application needs the API address `https://orders.example.com` in `main.go` to match the audience of your tokens, and the project roles and scopes used in `main.go` must exist in your Zitadel project. The names are in the constants at the top of `main.go`.

## MCP

This example does not serve an MCP server, and the `ginauth` connector does not support MCP. For an MCP server, see `packages/auth-go/examples/mcp`.

## Test values

The values in `Makefile` and `mock.json` are test values for the mock only. `.env.example` lists the names of the values without any value.
