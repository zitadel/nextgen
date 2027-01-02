"""ASGI: the login routes and guards. The library runs in worker threads."""

from __future__ import annotations

import asyncio
import threading
from collections.abc import AsyncIterator, Awaitable, Callable, MutableMapping
from typing import Any
from urllib.parse import quote

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.guard.guard import ZitadelGuard, ZitadelGuardContext, unwritten
from zitadel_auth.integrations.common import (
    MAX_BODY,
    ZitadelChecked,
    ZitadelWeb,
    build_request,
    check,
)
from zitadel_auth.port.transport import Request, Response, Stream

Scope = MutableMapping[str, Any]
Receive = Callable[[], Awaitable[MutableMapping[str, Any]]]
Send = Callable[[MutableMapping[str, Any]], Awaitable[None]]
App = Callable[[Scope, Receive, Send], Awaitable[None]]


def request_from_scope(scope: Scope, body: bytes = b"") -> Request:
    headers = [
        (name.decode("latin-1"), value.decode("latin-1")) for name, value in scope["headers"]
    ]
    server = scope.get("server") or ("localhost", None)
    host = next((v for n, v in headers if n.lower() == "host"), server[0])
    raw = scope.get("raw_path")
    path = raw.decode("latin-1").split("?", 1)[0] if raw else quote(scope["path"])
    client = scope.get("client")
    return build_request(
        scope.get("scheme", "http"),
        host,
        path,
        scope.get("query_string", b"").decode("latin-1"),
        scope.get("method", "GET"),
        headers,
        body,
        client[0] if client else None,
    )


async def read_body(receive: Receive) -> bytes:
    body = b""
    while True:
        message = await receive()
        body += message.get("body", b"")
        if not message.get("more_body") or len(body) >= MAX_BODY:
            return bytes(body[:MAX_BODY])


async def check_async(
    guard: ZitadelGuard, request: Request, earlier: ZitadelGuardContext | None = None
) -> ZitadelChecked:
    return await asyncio.to_thread(check, guard, request, earlier)


# The chunks that are taken from a stream before the client has taken them.
_CHUNKS_AHEAD = 16


async def chunks_of(stream: Stream) -> AsyncIterator[bytes]:
    """The chunks of a stream, taken from it only as fast as they are used."""
    loop = asyncio.get_running_loop()
    chunks: asyncio.Queue[bytes | None] = asyncio.Queue()
    room = threading.Semaphore(_CHUNKS_AHEAD)

    def pump() -> None:
        # A thread of its own, so that open streams do not use up the worker threads.
        try:
            for chunk in stream:
                room.acquire()
                if loop.is_closed():
                    break
                loop.call_soon_threadsafe(chunks.put_nowait, chunk)
        finally:
            if not loop.is_closed():
                loop.call_soon_threadsafe(chunks.put_nowait, None)

    threading.Thread(target=pump, daemon=True).start()
    try:
        while (chunk := await chunks.get()) is not None:
            room.release()
            yield chunk
    finally:
        stream.close()
        room.release()


async def respond(response: Response, send: Send, receive: Receive | None = None) -> None:
    headers = [(n.lower().encode("latin-1"), v.encode("latin-1")) for n, v in response.headers]
    await send({"type": "http.response.start", "status": response.status, "headers": headers})
    if response.stream is None:
        await send({"type": "http.response.body", "body": response.body})
        return
    stream = response.stream

    async def gone() -> None:
        while receive is not None and (await receive())["type"] != "http.disconnect":
            pass
        if receive is not None:
            stream.close()

    watching = asyncio.ensure_future(gone())
    try:
        async for chunk in chunks_of(stream):
            await send({"type": "http.response.body", "body": chunk, "more_body": True})
        await send({"type": "http.response.body", "body": b""})
    finally:
        watching.cancel()
        stream.close()


class ZitadelAsgiMiddleware:
    """Serves the login routes. It also adds the headers that a guard of a route asks for."""

    def __init__(self, app: App, auth: ZitadelAuth) -> None:
        self.app = app
        self._web = ZitadelWeb(auth)

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope["type"] != "http":
            await self.app(scope, receive, send)
            return
        if self._web.owns(scope["path"]):
            request = request_from_scope(scope, await read_body(receive))
            await respond(await asyncio.to_thread(self._web.handle, request), send)
            return
        added: list[tuple[str, str]] = scope.setdefault("zitadel.headers", [])

        async def sending(message: MutableMapping[str, Any]) -> None:
            if message["type"] == "http.response.start" and added:
                extra = [(n.lower().encode("latin-1"), v.encode("latin-1")) for n, v in added]
                names = {n for n, _ in extra}
                kept = [
                    (n, v)
                    for n, v in message.get("headers", [])
                    if n.lower() != b"cache-control" or b"cache-control" not in names
                ]
                written = [v.decode("latin-1") for n, v in kept if n.lower() == b"set-cookie"]
                extra = [
                    (n, v)
                    for n, v in extra
                    if n != b"set-cookie" or unwritten(written, [v.decode("latin-1")])
                ]
                message = {**message, "headers": kept + extra}
            await send(message)

        await self.app(scope, receive, sending)
