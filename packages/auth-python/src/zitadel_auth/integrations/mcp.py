"""The gate with the official MCP Python SDK (``pip install zitadel-auth[mcp]``).

    server = MCPServer("todos")
    app = server.streamable_http_app(
        stateless_http=True, json_response=True, host="0.0.0.0"
    )
    handler = ZitadelMcpAsgiHandler(app)
    gate = mcp(auth, handler, ZitadelMcpEndpointOptions(resource_url=...))
    serve = mcp_asgi_app(gate)

The answers of a ``GET`` and of ``subscriptions/listen`` are event streams and
stay open. Every other answer is read whole.
"""

from __future__ import annotations

import asyncio
import threading
from collections.abc import AsyncIterator, Callable, Iterator, MutableMapping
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
from zitadel_auth.port.web import Headers, Request, Response, Stream

AUTH_INFO_KEY = "zitadel.auth_info"
_AHEAD = 1 << 20


def _wake(loop: asyncio.AbstractEventLoop, done: asyncio.Event) -> None:
    if not loop.is_closed():
        loop.call_soon_threadsafe(done.set)


class _Paced(Stream):
    """A stream whose writer waits while too much of it is not read."""

    def __init__(self, loop: asyncio.AbstractEventLoop) -> None:
        super().__init__()
        self._loop = loop
        self._ahead = 0
        self._counted = threading.Lock()
        self._room = asyncio.Event()
        self.on_close(lambda: _wake(loop, self._room))

    def put(self, chunk: bytes) -> None:
        if self._closed.is_set():
            return
        with self._counted:
            self._ahead += len(chunk)
        super().put(chunk)

    async def drained(self) -> None:
        while not self._closed.is_set():
            self._room.clear()
            with self._counted:
                if self._ahead <= _AHEAD:
                    return
            await self._room.wait()

    def __iter__(self) -> Iterator[bytes]:
        for chunk in super().__iter__():
            with self._counted:
                self._ahead -= len(chunk)
            _wake(self._loop, self._room)
            yield chunk


class ZitadelMcpAsgiHandler:
    """Runs an ASGI MCP server, with its lifespan, on its own event loop."""

    def __init__(self, app: App, *, timeout: float = 120.0) -> None:
        self._app = app
        self._timeout = timeout
        self._tasks: set[asyncio.Task[None]] = set()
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
            for task in list(self._tasks):
                task.cancel()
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
        live = request.method == "GET" or (
            isinstance(parsed_body, dict) and parsed_body.get("method") == "subscriptions/listen"
        )
        response: Response = self._run(self._call(request, auth_info, live))
        return response

    async def _call(
        self, request: Request, auth_info: ZitadelMcpAuthInfo | None, live: bool
    ) -> Response:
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
        started = asyncio.Event()
        sent = False
        status, body = 500, bytearray()
        answered = Headers()
        loop = asyncio.get_running_loop()
        stream: _Paced | None = None

        async def receive() -> MutableMapping[str, Any]:
            nonlocal sent
            if not sent:
                sent = True
                return {"type": "http.request", "body": request.body, "more_body": False}
            await done.wait()
            return {"type": "http.disconnect"}

        async def send(message: MutableMapping[str, Any]) -> None:
            nonlocal status, stream
            if message["type"] == "http.response.start":
                status = message["status"]
                for name, value in message.get("headers", []):
                    answered.add(name.decode("latin-1"), value.decode("latin-1"))
                kind = (answered.get("content-type") or "").split(";")[0].strip().lower()
                if live and kind == "text/event-stream":
                    stream = _Paced(loop)
                    stream.on_close(lambda: _wake(loop, done))
                    started.set()
            elif message["type"] == "http.response.body":
                chunk = message.get("body", b"")
                if stream is not None:
                    stream.put(chunk)
                    await stream.drained()
                else:
                    body.extend(chunk)
                if not message.get("more_body"):
                    done.set()

        async def serve() -> None:
            try:
                await self._app(scope, receive, send)
            finally:
                done.set()
                started.set()
                if stream is not None:
                    stream.end()

        task = asyncio.ensure_future(serve())
        self._tasks.add(task)
        task.add_done_callback(self._tasks.discard)
        await started.wait()
        if stream is not None:
            return Response(status, answered, stream=stream)
        await task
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
        await respond(await asyncio.to_thread(gate.fetch, request), send, receive)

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


def mcp_http_client(send: Callable[[Request], Response]) -> Any:
    """The ``http_client`` of the MCP SDK's ``streamable_http_client`` around the
    function of ``ZitadelMcpClient.connect``:

        send = client.connect(server, owner=user_id)
        async with mcp_http_client(send) as http:
            async with streamable_http_client(server, http_client=http) as (read, write):
                ...

    The answer of a ``GET`` for events stays open; every other answer is read whole.
    """
    import httpx2

    class Events(httpx2.AsyncByteStream):
        def __init__(self, stream: Stream) -> None:
            self._stream = stream

        async def __aiter__(self) -> AsyncIterator[bytes]:
            loop = asyncio.get_running_loop()
            chunks: asyncio.Queue[bytes | None] = asyncio.Queue()

            def pump() -> None:
                # A thread of its own, so that open streams do not use up the worker threads.
                try:
                    for chunk in self._stream:
                        loop.call_soon_threadsafe(chunks.put_nowait, chunk)
                finally:
                    if not loop.is_closed():
                        loop.call_soon_threadsafe(chunks.put_nowait, None)

            threading.Thread(target=pump, daemon=True).start()
            try:
                while (chunk := await chunks.get()) is not None:
                    yield chunk
            finally:
                self._stream.close()

        async def aclose(self) -> None:
            self._stream.close()

    class Transport(httpx2.AsyncBaseTransport):
        async def handle_async_request(self, request: httpx2.Request) -> httpx2.Response:
            outgoing = Request(
                str(request.url),
                request.method,
                Headers(
                    [
                        (name, value)
                        for name, value in request.headers.multi_items()
                        if name.lower() not in ("host", "content-length", "accept-encoding")
                    ]
                ),
                await request.aread(),
                live=request.method == "GET",
            )
            answer = await asyncio.to_thread(send, outgoing)
            headers = [(n, v) for n, v in answer.headers if n.lower() != "content-length"]
            if answer.stream is not None:
                events = Events(answer.stream)
                return httpx2.Response(
                    answer.status, headers=headers, stream=events, request=request
                )
            return httpx2.Response(
                answer.status, headers=headers, content=answer.body, request=request
            )

    return httpx2.AsyncClient(transport=Transport(), follow_redirects=False)
