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

## Quick start

Set the variables of [Configuration](#configuration), then serve the routes of the library and protect your own.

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

## Login

`install(app, auth)` serves the login at `/auth/login` (GET), the callback at `/auth/callback`
(GET), the logout at `/auth/logout` (POST), the logout callback at `/auth/logout/callback` (GET)
and back-channel logout at `/auth/backchannel-logout` (POST).

`ZitadelLoopbackLogin(auth.login).login(webbrowser.open)` logs a user in from a terminal.

## Protect routes

`require(guard)` puts a guard in front of a route. Use `auth.guards.login()` to send an
anonymous browser to the login, `auth.guards.reject()` to answer it with 401, and
`auth.guards.role(ZitadelRole("admin"), team="acme")` to ask for a role in a team. Guards
stack with `ZitadelAllGuards`: every guard must proceed for the same caller.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is
not read, and a bad token is refused. Without such a header the cookie works as before.

### Webhooks

`ZitadelWebhookVerifier(signing_key, auth.services).verify(request)` gives the checked body. It
takes each call once, with a guard in the memory of the process. With several servers, pass
`ZitadelWebhookOptions(replay=ZitadelReplayGuard(cache))` with a shared cache. `replay=False`
turns the check off.

## Protect an API

`auth.resource(address)` accepts access tokens whose audience is the address, serves the
protected resource metadata (`.document`) and is a guard (`.guard()`). It takes `audiences`,
`scopes`, `roles` (all of them, in the active team), `callers` and `proofs`. With ZITADEL v4,
set `audiences` to the project ID (the list replaces the resource address) and give the API a
client secret, because the access tokens are opaque.

## Protect an MCP server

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

### MCP client

`ZitadelMcpClient(auth, ZitadelMcpClientOptions(store=...)).connect(server, owner=user_id)`
returns a function that sends a `Request` to the server with the token of that user. It raises
`ZitadelAuthError("login_required")` with `login_url`; `finish(request, owner=...)` handles the
redirect back. `connect_service(server)` calls as the application. Use a shared
`ZitadelTokenStore` when there is more than one process. A store of your own needs the
`secrets` of the configuration, which seal its values: without them the client raises
`config_invalid`. Without a store, tokens stay in memory.

The client uses the application's own client only for listed servers: `ZitadelMcpClientOptions(app_client_servers=["https://tools.example.com"])`. For the official SDK client, wrap the returned function with `zitadel_auth.integrations.mcp.mcp_http_client`.

## Sessions and logout

The session is kept in one sealed cookie, `__Host-zitadel-session`, with `HttpOnly`, `SameSite=Lax`
and `Secure`. Its idle and maximum lifetimes are `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX`
in seconds. A session that is not used for the idle time, or that reaches the maximum, ends.

Logout is a `POST`. `auth.logout.start(request, ZitadelLogoutStartOptions(return_to="/bye"))`
gives the `ZitadelRedirect` to send the browser to, with the cookies to clear. Back-channel
logout is a `POST` to `/auth/backchannel-logout`, served by `install`.

## Hosted login

Without a client ID, a project ID selects the hosted mode, which reads `ZITADEL_URL`,
`ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`. `ZitadelSignInOptions` sets the account name, the flow purpose and the team of the sign-in.

## Permissions

`roles(...)` and `create(...)` in `zitadel_auth.policy.policy` write the access rules of a tool,
a resource or a prompt. A decider given as `ZitadelAuthOptions(decider=...)` answers the COAZ
questions of a rule. The permission checks of the application are in `zitadel_auth.permission`.
See [permissions](docs/permission.md).

## Configuration

`ZitadelAuthConfig.from_env(os.environ)` reads:

| Variable | Use |
| --- | --- |
| `ZITADEL_ISSUER`, `ZITADEL_CLIENT_ID` | required |
| `ZITADEL_CLIENT_SECRET` | confidential applications |
| `ZITADEL_REDIRECT_URL`, `ZITADEL_SECRET`, `ZITADEL_SESSION_IDLE`, `ZITADEL_SESSION_MAX` | web login; the durations are seconds |
| `ZITADEL_URL`, `ZITADEL_PROJECT_ID`, `ZITADEL_PROJECT_SECRET` | the hosted mode, instead of a client ID |

`ZitadelAuthConfig.leeway_seconds` is the accepted clock difference, 60 by default and at most 300.
In a Django project, `ZITADEL_AUTH` in the settings holds the `ZitadelAuth` of the application.

`ZitadelAuthOptions` takes the parts that the application may replace. Each field is optional:
`transport`, `timeout`, `clock`, `random`, `wait_until`, `client_address`, `cache`, `locker`,
`session_source`, `credential`, `algorithms`, `authorize_steps`, `proof_sender`, `dpop`,
`login_hooks`, `logout_receivers`, `token_verifier`, `decider`, `default_guard`, `dialect`,
`mfa_acr_values`, `server_metadata`, `signing_keys`, `allowed_private_hosts` and `consent_origins`.

## Testing

`zitadel_auth.testkit.issuer.ZitadelFakeIssuer` is an issuer in memory: pass it as `transport`.
`zitadel_auth.testkit.contracts` checks your own cache, locker, store or other part. Contributors
find the commands in [AGENTS.md](AGENTS.md).

## Examples

Programs to try are in [examples](examples/README.md). The guides are in
[getting started](docs/getting-started.md), [login](docs/login.md), [sessions](docs/sessions.md),
[logout](docs/logout.md), [guards](docs/guards.md), [API protection](docs/api-protection.md),
[tokens](docs/tokens.md), [permissions](docs/permission.md), [MCP](docs/mcp.md),
[stolen token protection](docs/stolen-token-protection.md), [web components](docs/web-components.md),
[errors](docs/errors.md), [testing](docs/testing.md), [own implementations](docs/own-implementations.md)
and [standards](docs/standards.md).

## License

This library is released under the license in [LICENSE](LICENSE).
