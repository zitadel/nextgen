# web

A web application that logs users in with ZITADEL and guards its routes with the library. It shows sign-in, sign-out, a signed-in page, an API that takes a bearer token with a scope rule, an API with a role rule, the RFC 9728 metadata of the API, and an answer of the application for each refusal. It keeps the sessions in memory, so a restart logs everybody out. This program has no MCP endpoint: the MCP server is the [mcp](../mcp/README.md) example.

## Routes

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | signed in | Without a session the browser is sent to the mock login (302). |
| `/auth/login`, `/auth/callback`, `POST /auth/logout`, `/auth/backchannel-logout` | served by the library middleware | Not guarded by the application. |
| `GET /api/todos` | bearer token with the scope `todos:read` | JSON `{"status": 401 or 403, "message": "..."}`. A missing or bad token gets 401 with `WWW-Authenticate` and `resource_metadata`. A token without the scope gets 403 with `error="insufficient_scope"`. |
| `GET /api/admin` | bearer token with the role `admin` | The same JSON. A token without the role gets 403. |
| `GET /reports` | browser page with the role `admin` | A browser page load without a session is sent to the login page (302). Any other request without a session, and a request with a bearer token, gets 401 with `WWW-Authenticate: Bearer`. A signed-in user without the role gets 403. |
| `GET /.well-known/oauth-protected-resource/api` | public | The RFC 9728 metadata of the API. |

The API audience is the client ID, `web-example`. Every refusal keeps the status code and the headers of the library, and only its body is replaced: a path that starts with `/api/` gets JSON, and any other path gets an HTML page with a link back to the start. Redirects pass through untouched.

## Run it with the mock

Docker must run, and `make serve` in this folder starts the mock login server in `compose.yaml` and then the application. Press Ctrl+C to stop both. The values in the `Makefile` and `mock.json` are test values for the mock only.

```sh
make serve
```

The application listens on `APP_ORIGIN`, which defaults to `http://localhost:3000`, and the mock on `MOCK_PORT`, which defaults to 8080. When those ports are taken, set both:

```sh
make serve APP_ORIGIN=http://localhost:13000 MOCK_PORT=18080
```

Open the application at the origin and sign in. The mock shows a form, and any name such as `ada` signs the user in.

## Expected answers

With the mock, signed out and signed in as `ada`, and the tokens of the mock for the client IDs `web-example`, `no-scope` and `no-role`, these answers are expected:

| Case | Expected |
| --- | --- |
| Signed out browser page, `GET /` | 302 to the login |
| Signed out, `GET /api/todos` | 401 |
| Bad token, `GET /api/todos` | 401 |
| Wrong role, `GET /api/admin` | 403 |
| Missing scope, `GET /api/todos` | 403 with `insufficient_scope` |
| Right role and scope, `GET /api/admin` | 200 |
| Right role and scope, `GET /api/todos` | 200 |
| Signed out browser page, `GET /reports` | 302 to the login |
| Signed out API request, `GET /reports` | 401 with `WWW-Authenticate: Bearer` |
| Bearer token, browser page `GET /reports` | 401 with `WWW-Authenticate: Bearer` |
| Signed in, `GET /reports` | 200 |

To get a token of the mock for the API, use its client credentials grant, as in this sketch:

```sh
MOCK=http://localhost:8080/zitadel
curl -s -X POST "$MOCK/token" -d "grant_type=client_credentials&client_id=web-example&client_secret=demo-secret" \
  | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])'
```

## Files

`Sources/Web.swift` holds the whole program. `refused` and `protect` answer the refusals, and `mock.json` holds the token rules of the mock. `run.sh` starts the mock and the program, and the `Makefile` gives it `APP_ORIGIN` and `MOCK_PORT`.
