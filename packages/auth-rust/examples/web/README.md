# web

A web application that logs users in with Zitadel, on `tower` and `hyper` without a web framework. It shows sign-in, sign-out, a signed-in page, an API that takes a bearer token with a scope rule, an API with a role rule, the RFC 9728 metadata of the API, and an answer of the application for each refusal. The MCP server is not in this example, see [the MCP example](../mcp/README.md).

## Routes

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | signed in | Without a session the browser is sent to the login page (302). |
| `/auth/*` | served by `auth.routes()` | Not guarded by the application. |
| `GET /api/todos` | bearer token with the scope `todos:read` | JSON `{"status": 401 or 403, "message": "..."}`. A missing or bad token gets 401 with `WWW-Authenticate`. A token without the scope gets 403 with `error="insufficient_scope"`. |
| `GET /api/admin` | bearer token with the role `admin` | The same JSON. A token without the role gets 403. |
| `GET /reports` | browser page with the role `admin` | A browser page load without a session is sent to the login page (302). Any other request without a session gets 401 with `WWW-Authenticate`. A signed-in user without the role gets 403. |
| `GET /.well-known/oauth-protected-resource/api` | public | The RFC 9728 metadata of the API, with `scopes_supported`. |

The API audience is the client ID, `web-example`, in the mock. The application replaces the body of each refusal of `/api/*` and `/reports`, and keeps its status and headers, so `WWW-Authenticate` stays.

## Run it with the mock

Docker and Rust must be available. `make serve` in this folder starts the mock login server from `compose.yaml` and then the application, and stops both when you press Ctrl+C. The values in the `Makefile` and `mock.json` are test values for the mock only.

```sh
make serve
```

The application listens on `APP_ORIGIN`, which defaults to `http://localhost:3000`, and the mock on `MOCK_PORT`, which defaults to 8080. When those ports are taken, set both:

```sh
make serve APP_ORIGIN=http://localhost:13000 MOCK_PORT=18080
```

Open the application at the origin and sign in. The mock shows a form, and a name such as `ada` signs the user in.

## Try it

Get a token for the API with the client credentials grant of the mock, and put the `access_token` of the answer into `TOKEN`:

```sh
curl -s -X POST http://localhost:8080/zitadel/token -d 'grant_type=client_credentials&client_id=web-example&client_secret=demo-secret'
TOKEN=paste-the-access-token-here
```

Expected answers, with the application running:

```sh
curl -i http://localhost:3000/api/todos                                                    # 401, JSON
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/todos                  # 200, caller ada
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/admin                  # 200, role admin
curl -i http://localhost:3000/.well-known/oauth-protected-resource/api                     # 200, metadata
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/reports                    # 401, Bearer
```

`/reports` is a browser page: open it in a browser after you sign in. It shows the page only when the signed-in user has the role `admin`.

To try the refusals, ask for a token with `client_id=no-scope` in place of `web-example`: that token has the role `admin` and not the scope `todos:read`, so `/api/todos` answers 403. Ask with `client_id=no-role` for a token that has the scope and not the role, so `/api/admin` answers 403.

## Files

`src/main.rs` holds the whole application. `main` builds the auth object, the resources of the API and the routes. `refused` keeps the refusal of the library and writes the body of the application. `mock.json` holds the token rules of the mock.
