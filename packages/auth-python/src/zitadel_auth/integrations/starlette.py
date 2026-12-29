"""Starlette and FastAPI: ``install(app, auth)``, then ``Depends(require(guard))``."""

from __future__ import annotations

from collections.abc import Awaitable, Callable

from starlette.applications import Starlette
from starlette.requests import Request as StarletteRequest
from starlette.responses import Response as StarletteResponse

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.guard.guard import ZitadelGuard, ZitadelGuardContext
from zitadel_auth.integrations.asgi import (
    ZitadelAsgiMiddleware,
    check_async,
    request_from_scope,
)
from zitadel_auth.port.transport import Response


class ZitadelRefused(Exception):
    def __init__(self, response: Response) -> None:
        super().__init__(f"refused with {response.status}")
        self.response = response


def to_starlette(response: Response) -> StarletteResponse:
    out = StarletteResponse(response.body, response.status)
    for name, value in response.headers:
        out.headers.append(name, value)
    return out


def install(app: Starlette, auth: ZitadelAuth) -> None:
    async def refused(request: StarletteRequest, error: Exception) -> StarletteResponse:
        assert isinstance(error, ZitadelRefused)
        return to_starlette(error.response)

    app.add_middleware(ZitadelAsgiMiddleware, auth=auth)
    app.add_exception_handler(ZitadelRefused, refused)


def require(
    guard: ZitadelGuard,
) -> Callable[[StarletteRequest], Awaitable[ZitadelGuardContext]]:
    """A dependency of FastAPI. In Starlette, await it in the endpoint."""

    async def dependency(request: StarletteRequest) -> ZitadelGuardContext:
        found = request_from_scope(request.scope, await request.body())
        checked = await check_async(guard, found, request.scope.get("zitadel.context"))
        if checked.response is not None:
            raise ZitadelRefused(checked.response)
        request.scope.setdefault("zitadel.headers", []).extend(checked.headers)
        assert checked.context is not None
        request.scope["zitadel.context"] = checked.context
        return checked.context

    return dependency
