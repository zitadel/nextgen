# axum example

An axum application that shows each part of `zitadel-auth` with the feature `axum` and `mcp`: a PKCE login and logout, a page for a signed-in user, a bearer API, a role rule, a scope rule, the application's own error page and an MCP endpoint. The [axum section of the frameworks guide](../../docs/frameworks.md#axum) explains each part.

Routes of the application on port 3000: `/` (home, open to everyone), `/account` (signed in), `/admin` (role `admin`), `/reports` (scope `reports:read`), `/api/orders` (bearer token), `/mcp` (MCP endpoint), `/auth/login`, `/auth/callback` and `/auth/logout` (login routes).

## Run it against the mock login server

You need Docker, `make` and Rust. The ports 8080 and 3000 on `localhost` must be free. Run this command in this folder:

```sh
make serve
```

Open <http://localhost:3000> and follow the link to your account. The mock login server shows a form. Type any name and leave the claims field empty. The mock signs you in as `ada`, who has the role `admin` and the scope `reports:read`, so `/admin` and `/reports` answer too. Press Ctrl+C to stop the application and the login server.

## Run it against your own ZITADEL

Copy [.env.example](.env.example) to `.env`, fill in the values of your application, and run the program from this folder:

```sh
set -a; . ./.env; set +a
cargo run
```

Set `PORT` to use another port. `API_AUDIENCE` is the audience of the bearer token when it is not the address of the API, for example the ID of your project. Do not commit `.env`.

## Check that it boots

Without a login server the pages that need a session redirect to the login, and the bearer route answers `401`:

```sh
# Terminal 1: start the app. Press Ctrl+C there when you are done.
PORT=3100 ZITADEL_ISSUER=http://localhost:8080/zitadel ZITADEL_CLIENT_ID=todo-server \
  ZITADEL_CLIENT_SECRET=demo-secret ZITADEL_REDIRECT_URL=http://localhost:3100/auth/callback \
  ZITADEL_SECRET=0123456789abcdef0123456789abcdef ZITADEL_SESSION_IDLE=3600 \
  ZITADEL_SESSION_MAX=86400 cargo run
```

```sh
# Terminal 2: send the requests while the app runs.
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:3100/
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:3100/api/orders
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:3100/admin
curl -s -o /dev/null -w "%{http_code}\n" -H "Accept: text/html" http://localhost:3100/admin
```

The first request prints `200` and the second `401`. The third request, `/admin` with curl's own `Accept: */*`, prints `401`. The fourth asks for a page the way a browser does, with `Accept: text/html`, and prints `302`, the redirect to the login.
