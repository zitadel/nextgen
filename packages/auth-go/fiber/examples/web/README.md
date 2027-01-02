# fiber

A Fiber application that logs users in with Zitadel through `fiberauth` and guards its routes with the library. It shows sign-in, sign-out, a signed-in page, an API that takes a bearer token with a scope rule, an API with a role rule, the RFC 9728 metadata of the API, an MCP server mounted with the library's `policy.Serve` through `adaptor.HTTPHandler`, and an answer of the application for each refusal. The four framework examples (`examples/web`, `gin/examples/web`, `echo/examples/web`, `fiber/examples/web`) have the same routes, the same test users and the same answers.

## Routes

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | signed in | Without a session the browser is sent to the mock login (302). |
| `/auth/login`, `/auth/callback`, `POST /auth/logout`, `/auth/backchannel-logout` | served by `a.Routes()` | Not guarded by the application. |
| `GET /api/todos` | bearer token with the scope `todos:read` | JSON `{"status": 401 or 403, "message": "..."}`. A missing or bad token gets 401 with `WWW-Authenticate` and `resource_metadata`. A token without the scope gets 403 with `error="insufficient_scope"`. |
| `GET /api/admin` | bearer token with the role `admin` | The same JSON. A token without the role gets 403. |
| `GET /reports` | browser page with the role `admin` | A browser page load without a session is sent to the login page (302). Any other request without a session, and a request with a bearer token, gets 401 with `WWW-Authenticate: Bearer`. A signed-in user without the role gets 403. |
| `GET /.well-known/oauth-protected-resource/api` | public | The RFC 9728 metadata of the API, with `scopes_supported`. |
| `/mcp` | bearer token | Without a token, a `tools/call` gets 401. The tool `list_todos` needs the scope `todos:read`; without it the endpoint answers 403 `insufficient_scope` as plain text, because the MCP endpoint writes its own refusals. |

The API audience is the client ID, `web-example`, in all four examples. The error handler is `refused` in `main.go`.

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

## What was run

On 2 January 2027 this was run with `make serve APP_ORIGIN=http://localhost:13003 MOCK_PORT=18083`, because another project's mock already held ports 3000 and 8080, and the ports were free on this machine. The mock is the same image as in `compose.yaml`, with `mock.json` of this folder.

Sign-in and sign-out were run with curl and a cookie jar. `GET /auth/login` redirected to the mock, the form was posted with `username=ada`, the callback answered 303 to `/`, `GET /` answered 200 with `Hello ada.`, `POST /auth/logout` answered 303 to the end-session endpoint of the mock, and the next `GET /` with `Accept: text/html` answered 302.

The `/reports` cases were run after a sign-in with the cookie jar as `ada`. Its page answered 200 with `Reports for ada.`, and the signed-out and bearer cases are the ones in the table.

The refusal cases were run against the mock tokens, which the mock gives for these client IDs. `web-example` gives a token with the scope and the role. `no-scope` gives a token with the role and no scope. `no-role` gives a token with the scope and no role.

```sh
APP=http://localhost:13000; MOCK=http://localhost:18080/zitadel
token() { curl -s -X POST "$MOCK/token" -d "grant_type=client_credentials&client_id=$1&client_secret=demo-secret" | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])'; }
GOOD=$(token web-example); NOSCOPE=$(token no-scope); NOROLE=$(token no-role)
curl -s -o /dev/null -w '%{http_code}\n' -H "Accept: text/html" "$APP/"
curl -s -o /dev/null -w '%{http_code}\n' "$APP/api/todos"
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer not.a.token" "$APP/api/todos"
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $NOROLE" "$APP/api/admin"
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $NOSCOPE" "$APP/api/todos"
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $GOOD" "$APP/api/admin"
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $GOOD" "$APP/api/todos"
curl -s -o /dev/null -w '%{http_code}\n' "$APP/.well-known/oauth-protected-resource/api"
curl -s -o /dev/null -w '%{http_code}\n' -H "Accept: text/html" "$APP/reports"
curl -s -D - -o /dev/null -H "Accept: application/json" "$APP/reports" | grep -i '^HTTP\|^www-authenticate'
curl -s -D - -o /dev/null -H "Accept: text/html" -H "Authorization: Bearer $GOOD" "$APP/reports" | grep -i '^HTTP\|^www-authenticate'
```

The MCP cases were run with the streamable HTTP protocol of version 2025-06-18. A `tools/call` without a token answered 401. An `initialize` without a token answered 200, because the endpoint allows an anonymous handshake by default. With the token of `web-example`, the session was initialised with `initialize` and `notifications/initialized`, and then `tools/call` for `whoami` and for `list_todos` each answered 200. With the token of `no-scope`, `tools/call` for `list_todos` answered 403 with `insufficient_scope`. A bad token answered 401 on `tools/call`.

| Case | Expected | Observed |
| --- | --- | --- |
| Signed out browser page, `GET /` | redirect to login | 302 |
| Signed out, `GET /api/todos` | 401 | 401 |
| Bad token, `GET /api/todos` | 401 | 401 |
| Wrong role, `GET /api/admin` | 403 | 403 |
| Missing scope, `GET /api/todos` | 403 `insufficient_scope` | 403 `insufficient_scope` |
| Right role and scope, `GET /api/admin` | 200 | 200 |
| Right role and scope, `GET /api/todos` | 200 | 200 |
| Signed out browser page, `GET /reports` | redirect to login | 302 |
| Signed out API request, `GET /reports` | 401 with `WWW-Authenticate: Bearer` | 401 with `WWW-Authenticate: Bearer` |
| Bearer token, browser page `GET /reports` | 401 with `WWW-Authenticate: Bearer` | 401 with `WWW-Authenticate: Bearer` |
| Signed in, `GET /reports` | 200 | 200 |
| MCP without a token, `tools/call` | 401 | 401 |

## Files

`main.go` holds the whole application. `run` builds the auth object, creates the resources of the API and the MCP endpoint, and registers the routes with fiberauth.Register, fiberauth.Require, fiberauth.RequireWithConfig and fiberauth.ResourceDocument. `refused` answers the refusals of the API, and `mock.json` holds the token rules of the mock.
