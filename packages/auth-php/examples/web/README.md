# web

A PHP application that logs users in with Zitadel and guards its routes with the library. It shows sign-in, sign-out, a signed-in page, an API that takes a bearer token with a scope rule, an API with a role rule, the RFC 9728 metadata of the API, an MCP server in front of the library's `ZitadelMcpEndpoint`, and an answer of the application for each refusal.

## Routes

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | signed in | Without a session the browser is sent to the mock login (302). |
| `/auth/login`, `/auth/callback`, `POST /auth/logout`, `/auth/backchannel-logout` | served by `$auth->routes()` | Not guarded by the application. |
| `GET /api/todos` | bearer token with the scope `todos:read` | JSON `{"status": 401 or 403, "message": "..."}`. A missing or bad token gets 401 with `WWW-Authenticate` and `resource_metadata`. A token without the scope gets 403 with `error="insufficient_scope"`. |
| `GET /api/admin` | bearer token with the role `admin` | The same JSON. A token without the role gets 403. |
| `GET /reports` | browser page with the role `admin` | A browser page load without a session is sent to the login page (302). Any other request without a session, and a request with a bearer token, gets 401 with `WWW-Authenticate: Bearer`. A signed-in user without the role gets 403. |
| `GET /.well-known/oauth-protected-resource/api` | public | The RFC 9728 metadata of the API, with `scopes_supported`. |
| `/mcp` | bearer token | Without a token, a `tools/call` gets 401. The tool `list_todos` needs the scope `todos:read`. |
| `/.well-known/oauth-protected-resource/mcp` | public | The RFC 9728 metadata of the MCP server. |

The API audience is the client ID, `web-example`, for the API and for the MCP server. The refusals of the application are written by the closure `$refused` in `public/index.php`.

## Run it with the mock

Docker must run, and `make serve` in this folder starts the mock login server in `compose.yaml` and then the application. Press Ctrl+C to stop both. The values in the `Makefile`, `run.sh` and `mock.json` are test values for the mock only.

```sh
make serve
```

The application listens on `APP_ORIGIN`, which defaults to `http://localhost:3000`, and the mock on `MOCK_PORT`, which defaults to 8080. When those ports are taken, set both:

```sh
make serve APP_ORIGIN=http://localhost:13000 MOCK_PORT=18080
```

Open the application at the origin and sign in. The mock shows a form, and any name such as `ada` signs the user in.

The mock gives the client `web-example` a token with the scope `todos:read` and the role `admin`. The client `no-scope` gets a token with the role and no scope, and the client `no-role` gets a token with the scope and no role.

## Use ZITADEL v4

The examples use the default dialect of the library, which is the one for the next version of ZITADEL. To use ZITADEL v4.2.0, which is the version this was tested with, pass the V4 dialect as the fourth argument of the `ZitadelAuth` constructor in `public/index.php`:

```php
$auth = new ZitadelAuth(
    ZitadelAuthConfig::fromEnv($env),
    ZitadelHttpClient::from($client, $factory),
    new ZitadelPdoCache($database),
    new ZitadelAuthOptions(dialect: new ZitadelV4Dialect()),
);
```

Add `use Zitadel\Auth\Dialect\ZitadelV4Dialect;` and `use Zitadel\Auth\ZitadelAuthOptions;` to the file.
