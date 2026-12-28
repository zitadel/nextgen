"""ASGI: the login routes and guards. The library runs in worker threads."""

from __future__ import annotations

import asyncio
from collections.abc import Awaitable, Callable, MutableMapping
from typing import Any
from urllib.parse import quote

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.guard.guard import ZitadelGuard
from zitadel_auth.integrations.common import (
    MAX_BODY,
    ZitadelChecked,
    ZitadelWeb,
    build_request,
    check,
)
from zitadel_auth.port.web import Request, Response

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


async def check_async(guard: ZitadelGuard, request: Request) -> ZitadelChecked:
    return await asyncio.to_thread(check, guard, request)


async def respond(response: Response, send: Send) -> None:
    headers = [(n.lower().encode("latin-1"), v.encode("latin-1")) for n, v in response.headers]
    await send({"type": "http.response.start", "status": response.status, "headers": headers})
    await send({"type": "http.response.body", "body": response.body})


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
                message = {**message, "headers": kept + extra}
            await send(message)

        await self.app(scope, receive, sending)
