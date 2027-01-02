# web

A Starlette application that logs users in with Zitadel and guards its routes with the library. It shows sign-in, sign-out, a signed-in page, an API that takes a bearer token with a scope rule, an API with a role rule, the RFC 9728 metadata of the API, an MCP server served through `mcp(...)` and `mcp_asgi_app(...)`, and an answer of the application for each refusal. Sessions are kept in memory, so a restart signs everybody out.

## Routes

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | signed in | Without a session the browser is sent to the login (302). |
| `/auth/login`, `/auth/callback`, `POST /auth/logout`, `/auth/backchannel-logout` | served by the library | Not guarded by the application. |
| `GET /api/todos` | bearer token with the scope `todos:read` | JSON `{"status": 401 or 403, "message": "..."}`. A missing or bad token gets 401 with `WWW-Authenticate`. A token without the scope gets 403 with `error="insufficient_scope"`. |
| `GET /api/admin` | bearer token with the role `admin` | The same JSON. A token without the role gets 403. |
| `GET /reports` | browser page with the role `admin` | A browser page load without a session is sent to the login (302). Any other request without a session, and a request with a bearer token, gets 401 with `WWW-Authenticate`. A signed-in user without the role gets 403 as an HTML page. |
| `GET /.well-known/oauth-protected-resource/api` | public | The RFC 9728 metadata of the API, with `scopes_supported`. |
| `/mcp` | bearer token | Without a token, a `tools/call` gets 401. The tool `list_todos` needs the scope `todos:read`. |

The API audience is the client ID, `web-example`. The refusals of `/api/*` and `/reports` keep the status code and the headers of the library, and only the body is replaced. The handler for that is `refused` in `main.py`.

## Run it with the mock

Docker must run. `make serve` in this folder starts the mock login server from `compose.yaml` and then the application. Press Ctrl+C to stop both. The values in the `Makefile` and `mock.json` are test values for the mock only.

```sh
make serve
```

The application listens on `APP_ORIGIN`, which defaults to `http://localhost:3000`, and the mock on `MOCK_PORT`, which defaults to 8080. When those ports are taken, set both:

```sh
make serve APP_ORIGIN=http://localhost:13000 MOCK_PORT=18080
```

Open the application at the origin and sign in. The mock shows a form, and any name such as `ada` signs the user in.

## Run it yourself

Copy `.env.example` to `.env` and set the values, then load the file and start the program:

```sh
set -a; . ./.env; set +a
uv run --all-extras python main.py
```

The program reads `APP_ORIGIN` and uses its host and port to listen. The redirect URL of the application must be `APP_ORIGIN` followed by `/auth/callback`.

## Try it

With the application running, these checks are expected to answer as listed. Use the token of the mock client `web-example` from [the examples page](../README.md) for the bearer cases.

```sh
curl -s -o /dev/null -w '%{http_code}\n' -H "Accept: text/html" http://localhost:3000/
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:3000/api/todos
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/todos
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/admin
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:3000/reports
```

The expected answers are 302 for the signed-out browser page, 401 for the API without a token, 200 for both APIs with the token of `web-example`, and 302 for `/reports` without a session. A signed-in browser page gets 200 with the title `Reports`.
