# rocket example

A Rocket application that shows each part of `zitadel-auth` with the features `rocket` and `mcp`: a PKCE login and logout, a page for a signed-in user, a bearer API, a role rule, a scope rule, the application's own error page and an MCP endpoint. The [Rocket section of the frameworks guide](../../docs/frameworks.md#rocket) explains each part.

Routes of the application on port 3000: `/` (home, open to everyone), `/account` (signed in), `/admin` (role `admin`), `/reports` (scope `reports:read`), `/api/orders` (bearer token), `/mcp` (MCP endpoint), `/auth/login`, `/auth/callback` and `/auth/logout` (login routes).

## Run it against the mock login server

You need Docker, `make`, Rust and `python3`, which reads the token in the bearer API step. The ports 8080 and 3000 on `localhost` must be free. Run this command in this folder:

```sh
make serve
```

Open <http://localhost:3000> and follow the link to your account. The mock login server shows a form. Type any name and leave the claims field empty. The mock signs you in as `ada`, who has the role `admin` and the scope `reports:read`, so `/admin` and `/reports` answer too. Press Ctrl+C to stop the application and the login server.

## Call the bearer API

While `make serve` runs, a token of the mock carries the audience of the API. In another terminal:

```sh
TOKEN=$(curl -s -X POST http://localhost:8080/zitadel/token -d grant_type=client_credentials \
  -d client_id=todo-server -d client_secret=demo-secret | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])')
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/orders
curl -i http://localhost:3000/api/orders
```

The first request answers `200` with `Orders of ada`, and the second `401` with a `WWW-Authenticate` challenge.

## Run it against your own ZITADEL

Copy [.env.example](.env.example) to `.env`, fill in the values of your application, and run the program from this folder:

```sh
set -a; . ./.env; set +a
cargo run
```

Set `PORT` to use another port. `API_AUDIENCE` is the audience of the bearer token when it is not the address of the API, for example the ID of your project. Do not commit `.env`.

## Check that it boots without a login server

Without a login server, a page that needs a session redirects to the login, and the bearer route answers `401`:

```sh
# Terminal 1: start the app. Press Ctrl+C there when you are done.
PORT=3100 ZITADEL_ISSUER=http://localhost:8080/zitadel ZITADEL_CLIENT_ID=todo-server \
  ZITADEL_CLIENT_SECRET=demo-secret ZITADEL_REDIRECT_URL=http://localhost:3100/auth/callback \
  ZITADEL_SECRET=0123456789abcdef0123456789abcdef ZITADEL_SESSION_IDLE=3600 \
  ZITADEL_SESSION_MAX=86400 cargo run
```

```sh
# Terminal 2: send the requests while the app runs.
curl -s -o /dev/null -w "%{http_code}\n" -H "Accept: text/html" http://localhost:3100/account
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:3100/api/orders
```

The first request prints `302` and the second `401`.
