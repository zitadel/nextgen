# zitadel-auth

ZITADEL authentication for Python: web login (OAuth and OpenID Connect with PKCE), sessions,
logout and back-channel logout, the hosted proxy, API protection (JWT, introspection, DPoP,
HTTP message signatures), webhooks, MCP server authorization (access rules, COAZ, AuthZEN),
an MCP client and test fakes.

Pre-release and not published. Python 3.11 or later.

## Install

From a checkout, pick the extras you need: `fastapi`, `starlette`, `django`, `flask`, `mcp`.

```sh
uv add "zitadel-auth[fastapi] @ file:///path/to/packages/auth-python"
```

## Configuration

`ZitadelAuthConfig.from_env(os.environ)` reads:

| Variable | Use |
| --- | --- |
| `ZITADEL_ISSUER`, `ZITADEL_CLIENT_ID` | required |
| `ZITADEL_CLIENT_SECRET` | confidential applications |
| `ZITADEL_REDIRECT_URL`, `ZITADEL_SECRET`, `ZITADEL_SESSION_IDLE`, `ZITADEL_SESSION_MAX` | web login; the durations are seconds |
| `ZITADEL_URL`, `ZITADEL_PROJECT_ID`, `ZITADEL_PROJECT_SECRET` | the hosted mode, instead of a client ID |

`ZitadelAuthConfig.leeway_seconds` is the accepted clock difference, 60 by default and at most 300.

## Supported frameworks

| Framework | Module in `zitadel_auth.integrations` | Tested |
| --- | --- | --- |
| FastAPI | `fastapi`: `install(app, auth)`, `Depends(require(guard))` | Yes |
| Starlette | `starlette`: the same two functions | Through FastAPI |
| Flask | `flask`: `install(app, auth)`, `@require(guard)`, caller in `flask.g.zitadel` | Yes |
| Django | `django`: `ZitadelDjangoMiddleware` with `settings.ZITADEL_AUTH`, `@require(guard)` | `require` only, not the middleware |
| Any ASGI server | `asgi`: `ZitadelAsgiMiddleware(app, auth)` | Through FastAPI |
| Any WSGI server | `wsgi`: `ZitadelWsgi(auth, app)`, `guarded(guard, app)` | Through Flask |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

## Web applications

```python
import os

from fastapi import Depends, FastAPI

from zitadel_auth import ZitadelAuth, ZitadelAuthConfig, ZitadelGuardContext
from zitadel_auth.integrations.fastapi import install, require

auth = ZitadelAuth(ZitadelAuthConfig.from_env(os.environ))
app = FastAPI()
install(app, auth)  # serves /auth/login, the callback and logout


@app.get("/me")
def me(context: ZitadelGuardContext = Depends(require(auth.guards.login()))) -> str:
    return str(context.principal.id)
```

Logout is a `POST`.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

## APIs

`auth.resource(address)` accepts access tokens whose audience is the address, serves the
protected resource metadata (`.document`) and is a guard (`.guard()`). It takes `audiences`,
`scopes`, `roles` (all of them, in the active team), `callers` and `proofs`. With ZITADEL v4, set `audiences` to the project ID (the list replaces the resource address)
and give the API a client secret, because the access tokens are opaque.

## MCP servers

```python
from mcp.server.mcpserver import MCPServer

from zitadel_auth.integrations.mcp import ZitadelMcpAsgiHandler, mcp_asgi_app
from zitadel_auth.policy.endpoint import ZitadelMcpEndpointOptions, mcp
from zitadel_auth.policy.policy import roles

server = MCPServer("todos")


@server.tool(meta=roles("admin"))
def purge() -> str:
    return "purged"


handler = ZitadelMcpAsgiHandler(
    server.streamable_http_app(stateless_http=True, json_response=True, host="0.0.0.0")
)
gate = mcp(auth, handler, ZitadelMcpEndpointOptions(resource_url="https://tools.example.com/mcp"))
app = mcp_asgi_app(gate)
```

The gate keeps the event streams of a `GET` and of `subscriptions/listen` open and reads
every other answer whole, so stateless JSON responses are the simplest setup.
`auth_info(ctx)` gives a tool its caller, and `tool_context` with `gate.ask_url` asks the
user a question on a page of the application. `gate.ask_consent` offers the consent page of a
`consent_required` error the same way; see [the MCP guide](docs/mcp.md#consent).

## MCP client

`ZitadelMcpClient(auth, ZitadelMcpClientOptions(store=...)).connect(server, owner=user_id)`
returns a function that sends a `Request` to the server with the token of that user. It raises
`ZitadelAuthError("login_required")` with `login_url`; `finish(request, owner=...)` handles the
redirect back. `connect_service(server)` calls as the application. Use a shared
`ZitadelTokenStore` when there is more than one process. A store of your own needs the
`secrets` of the configuration, which seal its values: without them the client raises
`config_invalid`. Without a store, tokens stay in memory.

The client uses the application's own client only for listed servers: `ZitadelMcpClientOptions(app_client_servers=["https://tools.example.com"])`. For the official SDK client, wrap the returned function with `zitadel_auth.integrations.mcp.mcp_http_client`.

## Webhooks, command line programs, tests

- `ZitadelWebhookVerifier(signing_key, auth.services).verify(request)` gives the checked body. It takes each call once, with a guard in the memory of the process. With several servers, pass `ZitadelWebhookOptions(replay=ZitadelReplayGuard(cache))` with a shared cache. `replay=False` turns the check off.
- `ZitadelLoopbackLogin(auth.login).login(webbrowser.open)` logs a user in from a terminal.
- `zitadel_auth.testkit.issuer.ZitadelFakeIssuer` is an issuer in memory: pass it as `transport`.
  `zitadel_auth.testkit.contracts` checks your own cache, locker, store or other part.

## Development

See [AGENTS.md](AGENTS.md).

## Documentation

[Getting started](docs/getting-started.md), [login](docs/login.md), [sessions](docs/sessions.md), [logout](docs/logout.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md), [permissions](docs/permission.md), [MCP](docs/mcp.md), [stolen token protection](docs/stolen-token-protection.md), [web components](docs/web-components.md), [errors](docs/errors.md), [testing](docs/testing.md), [own implementations](docs/own-implementations.md), [standards](docs/standards.md). Programs to try are in [examples](examples/README.md).
