# web

A web application that logs users in with Zitadel and guards its routes with the library. It shows sign-in, sign-out, a signed-in page, an API that takes a bearer token with a scope rule, an API with a role rule, the RFC 9728 metadata of the API, an MCP server, and an answer of the application for each refusal. `WebApp.java` holds the whole application: `main` builds the auth object, the resources and the MCP server, and registers the routes, and `refused` answers the refusals of the guards.

## Routes

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | signed in (`guards().login()`) | Without a session the browser is sent to the mock login (302). |
| `/auth/...` | served by the library's `ZitadelServletFilter` | Not guarded by the application. |
| `GET /api/todos` | bearer token with the scope `todos:read` | JSON `{"status": 401 or 403, "message": "..."}`. A missing or bad token gets 401 with `WWW-Authenticate`. A token without the scope gets 403 with `insufficient_scope`. |
| `GET /api/admin` | bearer token with the role `admin` | The same JSON. A token without the role gets 403. |
| `GET /reports` | browser page with the role `admin` (`guards().role(...)`) | A browser page load without a session is sent to the login page (302). Any other request without a session, and a request with a bearer token, gets 401 with `WWW-Authenticate: Bearer`. A signed-in user without the role gets 403. |
| `GET /.well-known/oauth-protected-resource/api` | public | The RFC 9728 metadata of the API, with `scopes_supported`. |
| `/mcp` | bearer token or none | `ZitadelMcpServlet` with the metadata path `/.well-known/oauth-protected-resource/mcp`. The tool `list_todos` needs the scope `todos:read`. |

The audience of the API and the MCP server is the client ID, `web-example`, in the mock. The API resource is `APP_ORIGIN` plus `/api`, and the MCP resource is `APP_ORIGIN` plus `/mcp`.

A refusal of the library has no body, and the application writes the page or the JSON. For a path that starts with `/api/` the body is JSON, and for other paths it is an HTML page with the status text as title and heading, with a link back to the start.

## Run it with the mock

Docker must run. `make serve` in this folder starts the mock login server in `compose.yaml`, builds the library and the application, and starts the application. Press Ctrl+C to stop both. The values in the `Makefile` and `mock.json` are test values for the mock only.

```sh
make serve
```

The application listens on `APP_ORIGIN`, which defaults to `http://localhost:3000`, and the mock on `MOCK_PORT`, which defaults to 8080. When those ports are taken, set both:

```sh
make serve APP_ORIGIN=http://localhost:13000 MOCK_PORT=18080
```

Open the application at the origin and sign in. The mock shows a form, and any name such as `ada` signs the user in.

To run it against your own ZITADEL instead, copy `.env.example` to `.env`, fill it in, and start the class `WebApp` with those values, as `run.sh` does.

## Use ZITADEL v4

The examples follow the library's default dialect, which is the Nextgen one. To use ZITADEL v4.2.0 (tested), pass the V4 dialect to the library in `WebApp.java`:

```java
ZitadelAuth auth = new ZitadelAuth(config, ZitadelAuthOptions.builder().sessionSource(sessions)
        .dialect(new ZitadelV4Dialect()).build());
```

The classes are `com.zitadel.auth.ZitadelAuthOptions` and `com.zitadel.auth.dialect.ZitadelV4Dialect`.
