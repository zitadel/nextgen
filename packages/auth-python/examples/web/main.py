"""A web application that logs users in with ZITADEL, guards its routes and serves an MCP server."""

import html
import os
from http import HTTPStatus
from typing import Any
from urllib.parse import urlsplit

import uvicorn
from mcp.server.mcpserver import Context, MCPServer
from mcp.types import CallToolResult, TextContent
from starlette.applications import Starlette
from starlette.requests import Request
from starlette.responses import HTMLResponse, JSONResponse, Response
from starlette.routing import Route

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.identifier.identifier import ZitadelAudience, ZitadelRole, ZitadelScope
from zitadel_auth.integrations.mcp import ZitadelMcpAsgiHandler, auth_info, mcp_asgi_app
from zitadel_auth.integrations.starlette import ZitadelRefused, install, require, to_starlette
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.policy.endpoint import ZitadelMcpEndpointOptions, caller, mcp
from zitadel_auth.policy.policy import create
from zitadel_auth.port.port import system_clock
from zitadel_auth.session.sources import ZitadelMemoryStore, ZitadelStoredSession


class Asgi:
    def __init__(self, app: Any) -> None:
        self.app = app

    async def __call__(self, scope: Any, receive: Any, send: Any) -> None:
        await self.app(scope, receive, send)


origin = os.environ.get("APP_ORIGIN") or "http://localhost:3000"
config = ZitadelAuthConfig.from_env(os.environ)
assert config.lifetime is not None and config.client_id is not None
sessions = ZitadelStoredSession(
    store=ZitadelMemoryStore(),
    sealer=ZitadelSealer(config.secrets),
    lifetime=config.lifetime,
    clock=system_clock,
)
auth = ZitadelAuth(config, ZitadelAuthOptions(session_source=sessions))
audience = ZitadelAudience.from_string(config.client_id)
api_address = f"{origin}/api"
todos = auth.resource(
    api_address, audiences=[audience], scopes=[ZitadelScope.from_string("todos:read")]
)
admin = auth.resource(api_address, audiences=[audience], roles=[ZitadelRole("admin")])
signed_in = require(auth.guards.login())
check_todos = require(todos.guard())
check_admin = require(admin.guard())
check_reports = require(auth.guards.role(ZitadelRole("admin")))

server = MCPServer("todo-demo", version="1")


def text(value: str) -> CallToolResult:
    return CallToolResult(content=[TextContent(type="text", text=value)], is_error=False)


@server.tool(description="Says who you are.")
def whoami(context: Context) -> CallToolResult:
    principal = caller(auth_info(context))
    return text("" if principal is None else str(principal.id))


@server.tool(description="Lists the to-dos.", meta=create(scopes=["todos:read"]))
def list_todos() -> CallToolResult:
    return text("Write the report\nReview the pull request")


endpoint = mcp(
    auth,
    ZitadelMcpAsgiHandler(
        server.streamable_http_app(stateless_http=True, json_response=True, host="0.0.0.0")
    ),
    ZitadelMcpEndpointOptions(resource_url=f"{origin}/mcp", audiences=[audience]),
)
mcp_app = Asgi(mcp_asgi_app(endpoint))


def status_text(status: int) -> str:
    try:
        return HTTPStatus(status).phrase
    except ValueError:
        return ""


def page(status: int, title: str, body: str) -> HTMLResponse:
    escaped = html.escape(title)
    document = (
        '<!doctype html>\n<meta charset="utf-8">\n'
        f"<title>{escaped}</title>\n<h1>{escaped}</h1>\n{body}\n"
    )
    return HTMLResponse(document, status_code=status)


def refusal_message(status: int) -> str:
    if status == 401:
        return "Send a valid bearer token to use this route."
    if status == 403:
        return "Your token does not have the scope or role that this route needs."
    return "The server could not check your access. Try again later."


async def refused(request: Request, error: Exception) -> Response:
    assert isinstance(error, ZitadelRefused)
    found = error.response
    if found.status < 400:
        return to_starlette(found)
    message = refusal_message(found.status)
    answer: Response
    if request.url.path.startswith("/api/"):
        answer = JSONResponse(
            {"status": found.status, "message": message}, status_code=found.status
        )
    else:
        answer = page(
            found.status,
            status_text(found.status),
            f'<p>{html.escape(message)}</p>\n<p><a href="/">Back to the start</a></p>',
        )
    for name, value in found.headers:
        if name.lower() not in ("content-type", "content-length"):
            answer.headers.append(name, value)
    return answer


async def home(request: Request) -> HTMLResponse:
    session = (await signed_in(request)).session
    assert session is not None
    body = (
        f"<p>Hello {html.escape(str(session.user_id))}.</p>\n"
        '<form method="post" action="/auth/logout">'
        '<button type="submit">Sign out</button></form>'
    )
    return page(200, "Signed in", body)


async def todos_api(request: Request) -> JSONResponse:
    principal = (await check_todos(request)).principal
    assert principal is not None
    return JSONResponse(
        {
            "caller": str(principal.id),
            "todos": ["Write the report", "Review the pull request"],
        }
    )


async def admin_api(request: Request) -> JSONResponse:
    principal = (await check_admin(request)).principal
    assert principal is not None
    return JSONResponse({"caller": str(principal.id), "role": "admin"})


async def reports_page(request: Request) -> HTMLResponse:
    principal = (await check_reports(request)).principal
    assert principal is not None
    return page(200, "Reports", f"<p>Reports for {html.escape(str(principal.id))}.</p>")


async def todos_metadata(request: Request) -> Response:
    return to_starlette(todos.document.to_response())


app = Starlette(
    routes=[
        Route("/", home),
        Route("/api/todos", todos_api),
        Route("/api/admin", admin_api),
        Route("/reports", reports_page),
        Route("/.well-known/oauth-protected-resource/api", todos_metadata),
        Route("/mcp", mcp_app, methods=None),
        Route("/.well-known/oauth-protected-resource/mcp", mcp_app, methods=None),
        Route("/.well-known/oauth-authorization-server", mcp_app, methods=None),
    ]
)
app.router.redirect_slashes = False
install(app, auth)
app.add_exception_handler(ZitadelRefused, refused)


def main() -> None:
    address = urlsplit(origin)
    port = address.port or (443 if address.scheme == "https" else 80)
    uvicorn.run(app, host=address.hostname or "localhost", port=port)


if __name__ == "__main__":
    main()
