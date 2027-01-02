# web

A net/http application that logs users in with Zitadel and protects its routes with guards. It shows sign-in, sign-out, a signed-in page, a role rule, a scope rule, an API that takes a bearer token, and an application error page for each refusal. It keeps the sessions in memory, so a restart logs everybody out. A back-channel logout message of the server (`/auth/backchannel-logout`) ends a session.

## Routes

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | signed in | The start page with links. Without a session, the browser goes to the login. |
| `/auth/login`, `/auth/callback`, `POST /auth/logout`, `/auth/backchannel-logout` | served by `a.Routes()` | Not guarded by the application. |
| `/todos` | scope `todos:read` | An HTML page with status 403. |
| `/todos/new` | scope `todos:write` | An HTML page with status 403. The mock user does not have this scope, so the page shows the refusal. |
| `/admin` | role `admin` in the team of the user | An HTML page with status 403. |
| `/token` | signed in | The access token, for curl. Do not copy this page into a real application. |
| `GET /api/todos` | bearer token with scope `todos:read` | JSON with status 401 and `WWW-Authenticate` for no or a bad token, and status 403 with `error="insufficient_scope"` for a missing scope. |
| `POST /api/todos` | bearer token with scope `todos:write` | The same answers, with `todos:write` as the missing scope. |

The error handler is `refused` in `main.go`. It answers `/api/` paths with JSON and every other path with an HTML page. It does not remove the headers of the refusal, so `WWW-Authenticate` and any `Set-Cookie` reach the browser or the client.

## Quick start

Run `make serve` in this folder. It starts the mock login server in Docker and the application on http://localhost:3000, and stops both when you press Ctrl+C. You do not need a `.env` file for this. Docker must be running, and ports 3000 and 8080 must be free.

Open http://localhost:3000/ and log in with any name. The mock signs in every user with the role `admin` and the scope `todos:read`.

## Run with a `.env` file

Start the mock login server first. It listens on port 8080 with the file `compose.yaml`:

```sh
docker compose -p zitadel-example-go -f compose.yaml up -d --wait mock
```

Copy `.env.example` to `.env` and fill in the values. The mock needs these values:

- `ZITADEL_ISSUER=http://localhost:8080/zitadel`
- `ZITADEL_CLIENT_ID=web-example`
- `ZITADEL_CLIENT_SECRET=demo-secret`
- `ZITADEL_REDIRECT_URL=http://localhost:3000/auth/callback`

Set `ZITADEL_SECRET` to 32 random bytes in hex, and the session lifetimes `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX` in seconds. Then load the file into the environment and start the program:

```sh
set -a; . ./.env; set +a
GOWORK=off go run .
```

Stop the program with Ctrl+C, and stop the mock with `docker compose -p zitadel-example-go -f compose.yaml down`.

## Try the API

Log in at http://localhost:3000/ in a browser, then open http://localhost:3000/token and copy the token. Call the API with it:

```sh
TOKEN=<the token from /token>
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/todos
curl -i -X POST -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/todos
```

The first call returns the list. The second call returns 403 with `insufficient_scope`, because the mock token has only `todos:read`. Call without the header to see the 401 and its `WWW-Authenticate` challenge.
