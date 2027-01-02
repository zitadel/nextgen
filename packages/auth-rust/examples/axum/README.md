# axum example

This program shows `zitadel-auth` with axum. It serves the same routes as the [web example](../web/README.md) on `APP_ORIGIN`, which defaults to `http://localhost:3000`: the login and logout routes, the signed-in page, two bearer APIs, the reports page with the role rule, the metadata of the API, and the application's own answers to refusals. It uses the axum router with a middleware that writes the refusals of the application. It also serves the MCP endpoint of the [MCP example](../mcp/README.md).

## Routes

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | signed in | Without a session the browser is sent to the login page (302). |
| `/auth/*` | served by `auth.routes()` | Not guarded by the application. |
| `GET /api/todos` | bearer token with the scope `todos:read` | JSON `{"status": 401 or 403, "message": "..."}`, with the headers of the refusal. |
| `GET /api/admin` | bearer token with the role `admin` | The same JSON. |
| `GET /reports` | browser page with the role `admin` | HTML page with the status and a message, with the headers of the refusal. |
| `GET /.well-known/oauth-protected-resource/api` | public | The RFC 9728 metadata of the API, with `scopes_supported`. |
| `/mcp` | bearer token, the MCP tools | The MCP endpoint, see [the MCP example](../mcp/README.md). |

## Run it with the mock

Docker and Rust must be available. `make serve` in this folder starts the mock login server from `compose.yaml` in the [web example](../web/) and then the application, and stops both when you press Ctrl+C. The values in the `Makefile` and `mock.json` are test values for the mock only.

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
curl -i http://localhost:3000/api/todos                                   # 401, JSON
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/todos # 200, JSON with the caller
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/admin # 200, JSON with the role admin
curl -i http://localhost:3000/.well-known/oauth-protected-resource/api    # 200, metadata
```

To try the refusals, ask for a token with `client_id=no-scope` in place of `web-example`: that token has the role `admin` and not the scope `todos:read`, so `/api/todos` answers 403. Ask with `client_id=no-role` for a token that has the scope and not the role, so `/api/admin` answers 403.

## Files

`src/main.rs` holds the whole application.
