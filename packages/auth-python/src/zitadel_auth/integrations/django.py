"""Django: ``ZITADEL_AUTH`` in the settings, the middleware and ``@require(guard)``."""

from __future__ import annotations

from collections.abc import Callable
from functools import wraps
from typing import Any

from django.conf import settings
from django.core.exceptions import ImproperlyConfigured
from django.http import HttpRequest, HttpResponse

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.guard.guard import ZitadelGuard, unwritten
from zitadel_auth.integrations.common import MAX_BODY, ZitadelWeb, build_request, check
from zitadel_auth.port.transport import Request, Response


def request_from_django(request: HttpRequest) -> Request:
    meta = request.META
    full = request.get_full_path()
    path, _, query = full.partition("?")
    length = meta.get("CONTENT_LENGTH") or "0"
    large = length.isdigit() and int(length) >= MAX_BODY
    return build_request(
        request.scheme or "http",
        request.get_host(),
        path,
        query,
        request.method or "GET",
        list(request.headers.items()),
        b"\0" * MAX_BODY if large else request.body,
        meta.get("REMOTE_ADDR"),
    )


def to_django(response: Response) -> HttpResponse:
    out = HttpResponse(response.body, status=response.status)
    del out["content-type"]
    for name, value in response.headers:
        if name.lower() == "set-cookie":
            _cookie(out, value)
        else:
            out[name] = f"{out[name]}, {value}" if name in out else value
    return out


def _cookie(out: HttpResponse, header: str) -> None:
    pair, *attributes = [part.strip() for part in header.split(";")]
    name, _, value = pair.partition("=")
    # The value is kept as it is: Django would quote it.
    out.cookies[name] = ""
    morsel = out.cookies[name]
    morsel.set(name, value, value)
    for attribute in attributes:
        key, equals, content = attribute.partition("=")
        if key.lower() in morsel:
            morsel[key.lower()] = content if equals else True


class ZitadelDjangoMiddleware:
    """Serves the login routes. ``settings.ZITADEL_AUTH`` is a ``ZitadelAuth``."""

    def __init__(self, get_response: Callable[[HttpRequest], HttpResponse]) -> None:
        auth = getattr(settings, "ZITADEL_AUTH", None)
        if not isinstance(auth, ZitadelAuth):
            raise ImproperlyConfigured("ZITADEL_AUTH must be a ZitadelAuth")
        self._web = ZitadelWeb(auth)
        self._next = get_response

    def __call__(self, request: HttpRequest) -> HttpResponse:
        if self._web.owns(request.path):
            return to_django(self._web.handle(request_from_django(request)))
        return self._next(request)


def require(
    guard: ZitadelGuard,
) -> Callable[[Callable[..., HttpResponse]], Callable[..., HttpResponse]]:
    """The view finds the caller in ``request.zitadel``.

    Django keeps its own CSRF protection, so a token API also needs ``csrf_exempt``.
    """

    def decorator(view: Callable[..., HttpResponse]) -> Callable[..., HttpResponse]:
        @wraps(view)
        def wrapped(request: HttpRequest, *args: Any, **kwargs: Any) -> HttpResponse:
            earlier = getattr(request, "zitadel", None)
            checked = check(guard, request_from_django(request), earlier)
            if checked.response is not None:
                return to_django(checked.response)
            request.zitadel = checked.context  # type: ignore[attr-defined]
            answer = view(request, *args, **kwargs)
            written = [f"{one}=" for one in answer.cookies]
            for name, value in checked.headers:
                if name.lower() == "set-cookie":
                    if unwritten(written, [value]):
                        _cookie(answer, value)
                else:
                    answer[name] = value
            return answer

        return wrapped

    return decorator
