"""The gate with the official MCP Python SDK (``pip install zitadel-auth[mcp]``).

    server = MCPServer("todos")
    app = server.streamable_http_app(
        stateless_http=True, json_response=True, host="0.0.0.0"
    )
    handler = ZitadelMcpAsgiHandler(app)
    gate = mcp(auth, handler, ZitadelMcpEndpointOptions(resource_url=...))
    serve = mcp_asgi_app(gate)

Answers are buffered, so the server-sent stream of a ``GET`` is not offered
(the gate answers 405, which the protocol allows).
"""

from __future__ import annotations

import asyncio
import threading
from collections.abc import MutableMapping
from typing import Any
from urllib.parse import urlsplit

from zitadel_auth.integrations.asgi import (
    App,
    Receive,
    Scope,
    Send,
    request_from_scope,
    respond,
)
from zitadel_auth.policy.endpoint import ZitadelMcpAuthInfo, ZitadelMcpEndpoint
from zitadel_auth.policy.question import ZitadelToolCall, ZitadelToolContext
from zitadel_auth.port.web import Headers, Request, Response

AUTH_INFO_KEY = "zitadel.auth_info"


class ZitadelMcpAsgiHandler:
    """Runs an ASGI MCP server, with its lifespan, on its own event loop."""

    def __init__(self, app: App, *, timeout: float = 120.0) -> None:
        self._app = app
        self._timeout = timeout
        self._loop = asyncio.new_event_loop()
        self._thread = threading.Thread(target=self._loop.run_forever, daemon=True)
        self._thread.start()
        self._inbox: asyncio.Queue[MutableMapping[str, Any]] | None = None
        self._lifespan: Any = None
        self._run(self._start())

    def _run(self, coroutine: Any) -> Any:
        return asyncio.run_coroutine_threadsafe(coroutine, self._loop).result(self._timeout)

    async def _start(self) -> None:
        inbox: asyncio.Queue[MutableMapping[str, Any]] = asyncio.Queue()
        started = asyncio.Event()
        self._inbox = inbox

        async def send(message: MutableMapping[str, Any]) -> None:
            started.set()

        async def serve() -> None:
            try:
                await self._app({"type": "lifespan", "asgi": {"version": "3.0"}}, inbox.get, send)
            finally:
                started.set()

        await inbox.put({"type": "lifespan.startup"})
        self._lifespan = asyncio.ensure_future(serve())
        await started.wait()

    def close(self) -> None:
        async def stop() -> None:
            if self._inbox is not None:
                await self._inbox.put({"type": "lifespan.shutdown"})
            await asyncio.wait([self._lifespan], timeout=5)

        self._run(stop())
        self._loop.call_soon_threadsafe(self._loop.stop)
        self._thread.join(5)

    def fetch(
        self,
        request: Request,
        auth_info: ZitadelMcpAuthInfo | None = None,
        parsed_body: Any = None,
    ) -> Response:
        if request.method == "GET":
            return Response(405, Headers({"allow": "POST, DELETE"}))
        response: Response = self._run(self._call(request, auth_info))
        return response

    async def _call(self, request: Request, auth_info: ZitadelMcpAuthInfo | None) -> Response:
        url = urlsplit(request.url)
        headers = [
            (name.lower().encode("latin-1"), value.encode("latin-1"))
            for name, value in request.headers
            if name.lower() != "content-length"
        ]
        if "host" not in request.headers:
            headers.append((b"host", url.netloc.encode("latin-1")))
        headers.append((b"content-length", str(len(request.body)).encode()))
        scope: dict[str, Any] = {
            "type": "http",
            "asgi": {"version": "3.0"},
            "http_version": "1.1",
            "method": request.method,
            "scheme": url.scheme,
            "path": url.path or "/",
            "raw_path": (url.path or "/").encode("latin-1"),
            "query_string": url.query.encode("latin-1"),
            "root_path": "",
            "headers": headers,
            "client": None,
            "server": (url.hostname or "localhost", url.port),
            AUTH_INFO_KEY: auth_info,
        }
        done = asyncio.Event()
        sent = False
        status, body = 500, bytearray()
        answered = Headers()

        async def receive() -> MutableMapping[str, Any]:
            nonlocal sent
            if not sent:
                sent = True
                return {"type": "http.request", "body": request.body, "more_body": False}
            await done.wait()
            return {"type": "http.disconnect"}

        async def send(message: MutableMapping[str, Any]) -> None:
            nonlocal status
            if message["type"] == "http.response.start":
                status = message["status"]
                for name, value in message.get("headers", []):
                    answered.add(name.decode("latin-1"), value.decode("latin-1"))
            elif message["type"] == "http.response.body":
                body.extend(message.get("body", b""))
                if not message.get("more_body"):
                    done.set()

        try:
            await self._app(scope, receive, send)
        finally:
            done.set()
        return Response(status, answered, bytes(body))


def mcp_asgi_app(gate: ZitadelMcpEndpoint, *, body_limit: int = 16 * 1024 * 1024) -> App:
    """The gate as an ASGI application."""

    async def app(scope: Scope, receive: Receive, send: Send) -> None:
        if scope["type"] != "http":
            while scope["type"] == "lifespan":
                message = await receive()
                await send({"type": f"{message['type']}.complete"})
                if message["type"] == "lifespan.shutdown":
                    return
            return
        body = bytearray()
        while True:
            message = await receive()
            body.extend(message.get("body", b""))
            if not message.get("more_body") or len(body) > body_limit:
                break
        request = request_from_scope(scope, bytes(body))
        await respond(await asyncio.to_thread(gate.fetch, request), send)

    return app


def auth_info(context: Any) -> ZitadelMcpAuthInfo | None:
    """The caller of a tool, from the ``Context`` of the MCP SDK."""
    request = getattr(context.request_context, "request", None)
    found = None if request is None else request.scope.get(AUTH_INFO_KEY)
    return found if isinstance(found, ZitadelMcpAuthInfo) else None


def tool_context(context: Any, name: str, arguments: Any) -> ZitadelToolContext:
    """What ``ask_url`` needs, inside a tool."""
    info = auth_info(context)
    capabilities = getattr(context.request_context.session, "client_capabilities", None)
    elicitation = getattr(capabilities, "elicitation", None)
    return ZitadelToolContext(
        None if info is None else info.extra.get("principal"),
        ZitadelToolCall(name, arguments),
        getattr(elicitation, "url", None) is not None,
    )
