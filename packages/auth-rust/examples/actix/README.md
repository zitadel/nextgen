# actix example

An Actix Web application that shows each part of `zitadel-auth` with the feature `actix`: a PKCE login and logout, a page for a signed-in user, a bearer API, a role rule, a scope rule and the application's own error page. The [Actix Web section of the frameworks guide](../../docs/frameworks.md#actix-web) explains each part. This adapter has no MCP route, so the example shows none.

Routes of the application on port 3000: `/` (home, open to everyone), `/account` (signed in), `/admin` (role `admin`), `/reports` (scope `reports:read`), `/api/orders` (bearer token), `/auth/login`, `/auth/callback` and `/auth/logout` (login routes).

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

Set `PORT` to use another port. Do not commit `.env`.

## Check that it boots

```sh
# Terminal 1: start the app. Press Ctrl+C there when you are done.
PORT=3101 ZITADEL_ISSUER=http://localhost:8080/zitadel ZITADEL_CLIENT_ID=todo-server \
  ZITADEL_CLIENT_SECRET=demo-secret ZITADEL_REDIRECT_URL=http://localhost:3101/auth/callback \
  ZITADEL_SECRET=0123456789abcdef0123456789abcdef ZITADEL_SESSION_IDLE=3600 \
  ZITADEL_SESSION_MAX=86400 cargo run
```

```sh
# Terminal 2: send the requests while the app runs.
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:3101/
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:3101/api/orders
```

The first request prints `200` and the second `401`.
