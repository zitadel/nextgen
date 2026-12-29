import asyncio
import json
import time
from typing import Any

from mcp import ClientSession
from mcp.client.streamable_http import streamable_http_client
from mcp.server.mcpserver import MCPServer

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.integrations.mcp import ZitadelMcpAsgiHandler, mcp_http_client
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.policy.endpoint import ZitadelMcpEndpoint, ZitadelMcpEndpointOptions
from zitadel_auth.policy.policy import roles
from zitadel_auth.port.transport import Headers, Request, Response, Stream
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_URL = "https://tools.example.com/mcp"


def test_TheGateReadsTheRulesOfTheOfficialServer() -> None:
    server = MCPServer("todos")

    @server.tool(meta=roles("admin"))
    def purge() -> str:
        return "purged"

    @server.tool()
    def plain() -> str:
        return "plain"

    app = server.streamable_http_app(stateless_http=True, json_response=True, host="0.0.0.0")
    handler = ZitadelMcpAsgiHandler(app)
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    gate = ZitadelMcpEndpoint(
        auth,
        handler,
        ZitadelMcpEndpointOptions(resource_url=_URL, audiences=[issuer.client_id]),
    )

    def call(name: str) -> int:
        headers = Headers(
            {
                "authorization": f"Bearer {issuer.token({})}",
                "content-type": "application/json",
                "accept": "application/json, text/event-stream",
            }
        )
        body = {"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": name}}
        return gate.fetch(Request(_URL, "POST", headers, json.dumps(body).encode())).status

    try:
        assert call("plain") == 200
        assert call("purge") == 403
    finally:
        handler.close()


def _gated() -> tuple[ZitadelMcpEndpoint, ZitadelMcpAsgiHandler, str]:
    server = MCPServer("todos")

    @server.tool()
    def plain() -> str:
        return "plain"

    app = server.streamable_http_app(stateless_http=True, json_response=True, host="0.0.0.0")
    handler = ZitadelMcpAsgiHandler(app)
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    options = ZitadelMcpEndpointOptions(resource_url=_URL, audiences=[issuer.client_id])
    return ZitadelMcpEndpoint(auth, handler, options), handler, issuer.token({})


def test_TheClientOfTheOfficialSDKCallsThroughTheAdapter() -> None:
    _the_stream_of_a_get_stays_open()
    gate, handler, token = _gated()

    def send(request: Request) -> Response:
        request.headers.set("authorization", f"Bearer {token}")
        return gate.fetch(request)

    async def run() -> str:
        async with (
            mcp_http_client(send) as http,
            streamable_http_client(_URL, http_client=http) as streams,
            ClientSession(streams[0], streams[1]) as session,
        ):
            await session.initialize()
            result = await session.call_tool("plain", {})
            return result.content[0].text  # type: ignore[union-attr]

    try:
        assert asyncio.run(run()) == "plain"
    finally:
        handler.close()


def test_TheServerCannotWriteFarAheadOfTheReaderOfAStream() -> None:
    written: list[int] = []

    async def app(scope: Any, receive: Any, send: Any) -> None:
        if scope["type"] == "lifespan":
            await receive()
            await send({"type": "lifespan.startup.complete"})
            await receive()
            return
        headers = [(b"content-type", b"text/event-stream")]
        await send({"type": "http.response.start", "status": 200, "headers": headers})
        for number in range(8):
            body = b"x" * (1 << 20)
            await send({"type": "http.response.body", "body": body, "more_body": True})
            written.append(number)
        await send({"type": "http.response.body"})

    handler = ZitadelMcpAsgiHandler(app)
    try:
        answer = handler.fetch(Request("http://localhost/mcp", "GET", Headers()))
        assert answer.stream is not None
        time.sleep(0.2)
        assert len(written) < 3
        assert sum(map(len, answer.stream)) == 8 << 20
    finally:
        handler.close()


def _the_stream_of_a_get_stays_open() -> None:
    events = Stream()
    seen: list[Request] = []

    def send(request: Request) -> Response:
        seen.append(request)
        events.put(b"data: 1\n\n")
        return Response(200, Headers({"content-type": "text/event-stream"}), stream=events)

    async def run() -> bytes:
        async with (
            mcp_http_client(send) as http,
            http.stream("GET", _URL, headers={"accept": "text/event-stream"}) as answer,
        ):
            assert answer.status_code == 200
            return await anext(answer.aiter_bytes())

    ended: list[bool] = []
    events.on_close(lambda: ended.append(True))
    assert asyncio.run(run()) == b"data: 1\n\n"
    assert ended and seen[0].live


def test_ASubscriptionStaysOpenThroughTheGate() -> None:
    gate, handler, token = _gated()
    version = "2026-07-28"
    meta = {
        "io.modelcontextprotocol/protocolVersion": version,
        "io.modelcontextprotocol/clientInfo": {"name": "t", "version": "1"},
        "io.modelcontextprotocol/clientCapabilities": {},
    }
    message = {
        "jsonrpc": "2.0",
        "id": 1,
        "method": "subscriptions/listen",
        "params": {"notifications": {"toolsListChanged": True}, "_meta": meta},
    }
    headers = Headers(
        {
            "authorization": f"Bearer {token}",
            "content-type": "application/json",
            "accept": "application/json, text/event-stream",
            "mcp-protocol-version": version,
            "mcp-method": "subscriptions/listen",
        }
    )
    try:
        answer = gate.fetch(Request(_URL, "POST", headers, json.dumps(message).encode()))
        assert answer.status == 200 and answer.stream is not None
        first = next(iter(answer.stream))
        assert b"notifications/subscriptions/acknowledged" in first
        answer.stream.close()
    finally:
        handler.close()
