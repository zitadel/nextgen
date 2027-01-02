# web

A web application that logs users in with ZITADEL and guards its routes with the library. It shows sign-in, sign-out, a signed-in page, an API that takes a bearer token with the scope `todos:read`, an API that takes a bearer token with the role `admin`, the RFC 9728 metadata of the API, an MCP server on `/mcp`, and an answer of the application for each refusal. `WebApp.kt` holds the whole application, and `protect` and `refused` in it answer the refusals.

## Routes

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | signed in | Without a session the browser is sent to the login page (302). |
| `/auth/login`, `/auth/callback`, `POST /auth/logout`, `/auth/backchannel-logout` | served by `auth.routes()` | Not guarded by the application. |
| `GET /api/todos` | bearer token with the scope `todos:read` | JSON `{"status": 401 or 403, "message": "..."}`. A missing or bad token gets 401 with `WWW-Authenticate` and `resource_metadata`. A token without the scope gets 403 with `error="insufficient_scope"`. |
| `GET /api/admin` | bearer token with the role `admin` | The same JSON. A token without the role gets 403. |
| `GET /reports` | browser page with the role `admin` | A browser page load without a session is sent to the login page (302). Any other request without a session, and a request with a bearer token, gets 401 with `WWW-Authenticate: Bearer`. A signed-in user without the role gets 403. |
| `GET /.well-known/oauth-protected-resource/api` | public | The RFC 9728 metadata of the API, with `scopes_supported`. |
| `/mcp` | bearer token | Without a token the call gets 401. The tool `list_todos` needs the scope `todos:read`; without it the tool answers an error result. |
| `/.well-known/oauth-protected-resource/mcp` | public | The RFC 9728 metadata of the MCP server. |

The API and the MCP server take the client ID, `web-example`, as their audience. The API resource is `APP_ORIGIN` followed by `/api`, and the MCP resource is `APP_ORIGIN` followed by `/mcp`.

The application listens on the port of `APP_ORIGIN`, which defaults to `http://localhost:3000`. Its sessions are kept in memory, sealed with `ZITADEL_SECRET`, and last as long as `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX` allow.

## Run it with the mock

Docker must run. `make serve` in this folder starts the mock login server in `compose.yaml` and then the application. Press Ctrl+C to stop both. The values in `run.sh` and `mock.json` are test values for the mock only.

```sh
make serve
```

When ports 3000 and 8080 are taken, set `APP_ORIGIN` and `MOCK_PORT`:

```sh
make serve APP_ORIGIN=http://localhost:13000 MOCK_PORT=18080
```

Open the application at the origin and sign in. The mock shows a form, and any name such as `ada` signs the user in.

## Use ZITADEL v4

The examples use the library's default dialect, which is ZITADEL v5 (Nextgen). To use ZITADEL v4.2.0 (tested), pass the V4 dialect in the program when you build the instance. In `WebApp.kt`, build the instance with the dialect:

```kotlin
val auth = ZitadelAuth(config, ZitadelAuthOptions.builder().dialect(ZitadelV4Dialect()).sessionSource(sessions).build())
```

The classes are `com.zitadel.auth.auth.ZitadelAuthOptions` and `com.zitadel.auth.dialect.ZitadelV4Dialect`.
