import asyncio
from typing import Any

import fixture
import pytest
from mcp import ClientSession
from mcp.client.streamable_http import streamable_http_client
from mcp.server.mcpserver import MCPServer

from zitadel_auth.integrations.mcp import ZitadelMcpAsgiHandler, mcp_http_client
from zitadel_auth.policy.endpoint import ZitadelMcpEndpoint, ZitadelMcpEndpointOptions
from zitadel_auth.port.port import urllib_transport
from zitadel_auth.port.transport import Request, Response


def serve(app: fixture.App) -> str:
    """An MCP server with one tool behind the endpoint of the application."""
    server = MCPServer("orders")

    @server.tool()
    def list() -> str:
        return "none"

    handler = ZitadelMcpAsgiHandler(
        server.streamable_http_app(stateless_http=True, json_response=True, host="0.0.0.0")
    )
    address = f"{app.url}/mcp"
    endpoint = ZitadelMcpEndpoint(
        app.auth,
        handler,
        ZitadelMcpEndpointOptions(
            resource_url=address, audiences=[fixture.API], callers=("user", "service")
        ),
    )
    app.pages["/mcp"] = endpoint.fetch
    app.pages["/.well-known/"] = endpoint.fetch
    return address


def call(send: Any, address: str) -> str:
    async def run() -> str:
        async with (
            mcp_http_client(send) as http,
            streamable_http_client(address, http_client=http) as streams,
            ClientSession(streams[0], streams[1]) as session,
        ):
            await session.initialize()
            result = await session.call_tool("list", {})
            return result.content[0].text  # type: ignore[union-attr]

    return asyncio.run(run())


def test_AnMCPServerAnswersACallWithAToken() -> None:
    app = fixture.App()
    address = serve(app)
    token = app.auth.tokens.service(resource=fixture.API).token().reveal()

    def send(request: Request) -> Response:
        request.headers.set("authorization", f"Bearer {token}")
        return urllib_transport(request, 20)

    assert call(send, address) == "none"


def test_AnMCPServerRefusesACallWithoutAToken() -> None:
    address = serve(fixture.App())
    with pytest.raises(Exception):  # noqa: B017, PT011
        call(lambda request: urllib_transport(request, 20), address)
