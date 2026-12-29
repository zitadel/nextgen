"""WSGI: the login routes around an application, and a guard for one application."""

from __future__ import annotations

from collections.abc import Callable, Iterable
from typing import TYPE_CHECKING, Any
from urllib.parse import quote

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.guard.guard import ZitadelGuard, unwritten
from zitadel_auth.integrations.common import MAX_BODY, ZitadelWeb, build_request, check
from zitadel_auth.port.transport import Request, Response

if TYPE_CHECKING:
    from wsgiref.types import StartResponse, WSGIApplication, WSGIEnvironment


def request_from_environ(environ: WSGIEnvironment) -> Request:
    """The body is read and put back, so that the application can read it again."""
    import io

    try:
        length = int(environ.get("CONTENT_LENGTH") or 0)
    except ValueError:
        length = 0
    stream = environ.get("wsgi.input")
    body = b""
    if stream is not None and length > 0:
        body = stream.read(min(length, MAX_BODY))
        environ["wsgi.input"] = io.BytesIO(body)
    headers = [
        (key[5:].replace("_", "-").lower(), value)
        for key, value in environ.items()
        if key.startswith("HTTP_")
    ]
    headers += [
        (name, environ[key])
        for name, key in (("content-type", "CONTENT_TYPE"), ("content-length", "CONTENT_LENGTH"))
        if environ.get(key)
    ]
    raw = (environ.get("SCRIPT_NAME", "") + environ.get("PATH_INFO", "")).encode("latin-1")
    return build_request(
        environ.get("wsgi.url_scheme", "http"),
        environ.get("HTTP_HOST") or environ.get("SERVER_NAME", "localhost"),
        quote(raw, safe="/-_.!~*'();:@&=+$,"),
        environ.get("QUERY_STRING", ""),
        environ.get("REQUEST_METHOD", "GET"),
        headers,
        body,
        environ.get("REMOTE_ADDR"),
    )


def respond(response: Response, start_response: StartResponse) -> Iterable[bytes]:
    from http import HTTPStatus

    try:
        phrase = HTTPStatus(response.status).phrase
    except ValueError:
        phrase = ""
    start_response(f"{response.status} {phrase}", list(response.headers))
    return [response.body] if response.stream is None else response.stream


def _adding(start_response: StartResponse, added: list[tuple[str, str]]) -> Any:
    def start(status: str, headers: list[tuple[str, str]], exc_info: Any = None) -> Any:
        # The cache rule of a session cookie replaces the one of the application.
        names = {name.lower() for name, _ in added}
        kept = [
            (n, v) for n, v in headers if n.lower() != "cache-control" or n.lower() not in names
        ]
        written = [v for n, v in headers if n.lower() == "set-cookie"]
        extra = [(n, v) for n, v in added if n.lower() != "set-cookie" or unwritten(written, [v])]
        return start_response(status, kept + extra, exc_info)

    return start


class ZitadelWsgi:
    """``app.wsgi_app = ZitadelWsgi(auth, app.wsgi_app)``"""

    def __init__(self, auth: ZitadelAuth, app: WSGIApplication) -> None:
        self._web = ZitadelWeb(auth)
        self._app = app

    def __call__(self, environ: WSGIEnvironment, start_response: StartResponse) -> Iterable[bytes]:
        if self._web.owns(environ.get("PATH_INFO", "")):
            return respond(self._web.handle(request_from_environ(environ)), start_response)
        return self._app(environ, start_response)


def guarded(
    guard: ZitadelGuard, app: WSGIApplication
) -> Callable[[WSGIEnvironment, StartResponse], Iterable[bytes]]:
    """Runs ``app`` only when the guard passes. It reads ``environ["zitadel"]``."""

    def wrapped(environ: WSGIEnvironment, start_response: StartResponse) -> Iterable[bytes]:
        checked = check(guard, request_from_environ(environ), environ.get("zitadel"))
        if checked.response is not None:
            return respond(checked.response, start_response)
        environ["zitadel"] = checked.context
        return app(environ, _adding(start_response, checked.headers))

    return wrapped
