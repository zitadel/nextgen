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


class OversizeBody(Exception):
    """The body is over the limit, so the request is refused and never given to the application."""


def _read_body(environ: WSGIEnvironment) -> bytes:
    import io

    stream = environ.get("wsgi.input")
    if stream is None:
        return b""
    try:
        length = int(environ.get("CONTENT_LENGTH") or 0)
    except ValueError:
        length = 0
    if length > 0:
        if length >= MAX_BODY:
            raise OversizeBody
        body = bytes(stream.read(length))
    elif environ.get("wsgi.input_terminated"):
        # Without a length the body ends at the end of the input, read in bounded chunks.
        chunks: list[bytes] = []
        size = 0
        while size < MAX_BODY:
            chunk = stream.read(min(65536, MAX_BODY - size))
            if not chunk:
                break
            chunks.append(chunk)
            size += len(chunk)
        if size >= MAX_BODY:
            raise OversizeBody
        body = b"".join(chunks)
    else:
        body = b""
    environ["wsgi.input"] = io.BytesIO(body)
    return body


def request_from_environ(environ: WSGIEnvironment) -> Request:
    """The body is read and put back, so that the application can read it again.

    Raises ``OversizeBody`` for a body over the limit, which the caller answers with 413.
    """
    body = _read_body(environ)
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
            try:
                request = request_from_environ(environ)
            except OversizeBody:
                return respond(Response(413), start_response)
            return respond(self._web.handle(request), start_response)
        return self._app(environ, start_response)


def guarded(
    guard: ZitadelGuard, app: WSGIApplication
) -> Callable[[WSGIEnvironment, StartResponse], Iterable[bytes]]:
    """Runs ``app`` only when the guard passes. It reads ``environ["zitadel"]``."""

    def wrapped(environ: WSGIEnvironment, start_response: StartResponse) -> Iterable[bytes]:
        try:
            request = request_from_environ(environ)
        except OversizeBody:
            return respond(Response(413), start_response)
        checked = check(guard, request, environ.get("zitadel"))
        if checked.response is not None:
            return respond(checked.response, start_response)
        environ["zitadel"] = checked.context
        return app(environ, _adding(start_response, checked.headers))

    return wrapped
