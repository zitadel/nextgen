"""Requests, responses and the transport: what WSGI, ASGI and the library share."""

from __future__ import annotations

import contextlib
import http.client
import io
import queue
import socket
import threading
import time
import urllib.error
import urllib.request
from collections.abc import Callable, Iterable, Iterator, Mapping
from dataclasses import dataclass, field
from email.message import Message
from functools import partial
from typing import IO, Any
from urllib.parse import parse_qs, urlsplit

MAX_ANSWER = 1024 * 1024
REDIRECTS = frozenset({301, 302, 303, 307, 308})


class Headers:
    """Header lines, read without regard to the case of a name."""

    def __init__(self, items: Mapping[str, str] | Iterable[tuple[str, str]] = ()) -> None:
        pairs = items.items() if isinstance(items, Mapping) else items
        self._items: list[tuple[str, str]] = [(name, value) for name, value in pairs]

    def get_all(self, name: str) -> list[str]:
        wanted = name.lower()
        return [value for key, value in self._items if key.lower() == wanted]

    def get(self, name: str, default: str | None = None) -> str | None:
        """All lines of one name, joined with a comma as HTTP reads them."""
        values = self.get_all(name)
        if not values:
            return default
        return ("; " if name.lower() == "cookie" else ", ").join(values)

    def __getitem__(self, name: str) -> str:
        value = self.get(name)
        if value is None:
            raise KeyError(name)
        return value

    def __contains__(self, name: object) -> bool:
        return isinstance(name, str) and bool(self.get_all(name))

    def __iter__(self) -> Iterator[tuple[str, str]]:
        return iter(list(self._items))

    def __len__(self) -> int:
        return len(self._items)

    def add(self, name: str, value: str) -> None:
        if any(c in name or c in value for c in "\r\n\0"):
            raise ValueError("a header cannot hold a line break")
        self._items.append((name, value))

    def set(self, name: str, value: str) -> None:
        self.delete(name)
        self.add(name, value)

    def delete(self, name: str) -> None:
        wanted = name.lower()
        self._items = [(k, v) for k, v in self._items if k.lower() != wanted]

    def copy(self) -> Headers:
        return Headers(self._items)

    def __repr__(self) -> str:  # Values can be secrets.
        return f"Headers({sorted({k.lower() for k, _ in self._items})})"


@dataclass
class Request:
    """One HTTP request, incoming or outgoing. ``url`` is absolute."""

    url: str
    method: str = "GET"
    headers: Headers = field(default_factory=Headers)
    body: bytes = b""
    # A GET for an event stream that stays open: the answer comes as ``Response.stream``.
    live: bool = False
    pinned_address: str | None = None
    """The address that the MCP client checked. A transport of the application connects to it."""

    def __post_init__(self) -> None:
        if not isinstance(self.headers, Headers):
            self.headers = Headers(self.headers)

    @property
    def path(self) -> str:
        return urlsplit(self.url).path or "/"

    @property
    def query(self) -> dict[str, list[str]]:
        return parse_qs(urlsplit(self.url).query, keep_blank_values=True)

    def __repr__(self) -> str:
        return f"Request({self.method} {self.path})"


class Stream:
    """A body that arrives in chunks, such as an event stream. ``close`` ends it at once."""

    def __init__(self, on_close: Callable[[], None] | None = None) -> None:
        self._chunks: queue.SimpleQueue[bytes | None] = queue.SimpleQueue()
        self._closed = threading.Event()
        self._hooks: list[Callable[[], None]] = [] if on_close is None else [on_close]
        self._lock = threading.Lock()

    def put(self, chunk: bytes) -> None:
        if chunk and not self._closed.is_set():
            self._chunks.put(chunk)

    def end(self) -> None:
        """No more chunks come."""
        self._chunks.put(None)

    def on_close(self, hook: Callable[[], None]) -> None:
        with self._lock:
            if not self._closed.is_set():
                self._hooks.append(hook)
                return
        hook()

    def close(self) -> None:
        with self._lock:
            if self._closed.is_set():
                return
            self._closed.set()
            hooks, self._hooks = self._hooks, []
        self._chunks.put(None)
        for hook in hooks:
            hook()

    def __iter__(self) -> Iterator[bytes]:
        while True:
            chunk = self._chunks.get()
            if chunk is None or self._closed.is_set():
                break
            yield chunk
        self.close()


class _SocketStream(Stream):
    """The events of an answer, read from the socket only as fast as they are taken."""

    def __init__(self, answer: Any) -> None:
        reader: _BoundedReader = answer.reader
        reader.unbounded()
        super().__init__(reader.shutdown)
        self._answer = answer

    def __iter__(self) -> Iterator[bytes]:
        try:
            while not self._closed.is_set():
                chunk = self._answer.read1(65536)
                if not chunk or self._closed.is_set():
                    break
                yield chunk
        except (OSError, http.client.HTTPException, ValueError):
            pass
        finally:
            self.close()
            self._answer.close()


def _stays_open(request: Request, status: int, content_type: str | None) -> bool:
    kind = (content_type or "").split(";")[0].strip().lower()
    return (
        request.live and request.method == "GET" and status == 200 and kind == "text/event-stream"
    )


@dataclass
class Response:
    """One HTTP answer."""

    status: int = 200
    headers: Headers = field(default_factory=Headers)
    body: bytes = b""
    # Set instead of ``body`` for an event stream.
    stream: Stream | None = None

    def __post_init__(self) -> None:
        if not isinstance(self.headers, Headers):
            self.headers = Headers(self.headers)

    @property
    def ok(self) -> bool:
        return 200 <= self.status < 300

    def __repr__(self) -> str:
        return f"Response({self.status})"


# Sends one request. It never follows a redirect, and raises OSError when the
# server cannot be reached or the answer is too large or too slow. It gives the
# answer to a ``Request.live`` as ``Response.stream``; one that reads it whole
# holds the stream of a GET until its own timeout.
Transport = Callable[[Request, float], Response]


def _remaining(deadline: float) -> float:
    left = deadline - time.monotonic()
    if left <= 0:
        raise TimeoutError("the server is too slow")
    return left


class _BoundedReader(io.RawIOBase):
    """Each read of the socket gets only the time that is left of the whole request."""

    def __init__(self, sock: socket.socket, deadline: float) -> None:
        self._sock = sock
        self._raw = sock.makefile("rb", buffering=0)
        self._deadline: float | None = deadline

    def unbounded(self) -> None:
        """The headers of an event stream came in time; its events can come at any time."""
        self._deadline = None

    def readable(self) -> bool:
        return True

    def readinto(self, buffer: Any) -> int | None:
        deadline = self._deadline
        self._sock.settimeout(None if deadline is None else _remaining(deadline))
        return self._raw.readinto(buffer)

    def shutdown(self) -> None:
        # Not the method of SSLSocket, which drops the TLS state under a running read.
        with contextlib.suppress(OSError):
            socket.socket.shutdown(self._sock, socket.SHUT_RDWR)

    def close(self) -> None:
        self._raw.close()
        super().close()


class _BoundedConnection(http.client.HTTPConnection):
    """One deadline for the connection, the headers and the body."""

    def __init__(self, *args: Any, deadline: float, **kwargs: Any) -> None:
        super().__init__(*args, **kwargs)
        self._deadline = deadline
        self._create_connection = self._open_socket

        def respond(sock: socket.socket, *more: Any, **named: Any) -> http.client.HTTPResponse:
            response = http.client.HTTPResponse(sock, *more, **named)
            response.fp.close()
            reader = _BoundedReader(sock, deadline)
            response.fp = io.BufferedReader(reader)
            response.reader = reader  # type: ignore[attr-defined]
            return response

        self.response_class = respond  # type: ignore[assignment]

    def _open_socket(
        self, address: tuple[str, int], timeout: Any = None, source: Any = None
    ) -> socket.socket:
        failure = OSError("the name has no address")
        for family, kind, protocol, _, found in socket.getaddrinfo(
            *address, type=socket.SOCK_STREAM
        ):
            sock = socket.socket(family, kind, protocol)
            try:
                sock.settimeout(_remaining(self._deadline))
                if source:
                    sock.bind(source)
                sock.connect(found)
                # What is left is also the limit of a TLS handshake and of the sending.
                sock.settimeout(_remaining(self._deadline))
                return sock
            except OSError as error:
                sock.close()
                failure = error
        raise failure

    def send(self, data: Any) -> None:
        if self.sock is not None:
            self.sock.settimeout(_remaining(self._deadline))
        super().send(data)


class _BoundedHttpsConnection(_BoundedConnection, http.client.HTTPSConnection):
    pass


class _Request(urllib.request.Request):
    deadline: float


class _Http(urllib.request.HTTPHandler):
    def http_open(self, req: urllib.request.Request) -> Any:
        assert isinstance(req, _Request)
        return self.do_open(partial(_BoundedConnection, deadline=req.deadline), req)


class _Https(urllib.request.HTTPSHandler):
    def https_open(self, req: urllib.request.Request) -> Any:
        assert isinstance(req, _Request)
        return self.do_open(partial(_BoundedHttpsConnection, deadline=req.deadline), req)


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(
        self,
        req: urllib.request.Request,
        fp: IO[bytes],
        code: int,
        msg: str,
        headers: Message,
        newurl: str,
    ) -> None:
        return None


_OPENER = urllib.request.build_opener(_NoRedirect, _Http, _Https)


def urllib_transport(request: Request, timeout: float) -> Response:
    """The transport of the standard library. It reads the proxy settings of the environment."""
    if urlsplit(request.url).scheme not in ("http", "https"):
        raise OSError("unsupported address")
    headers: dict[str, str] = {}
    for name, value in request.headers:
        key = name.lower()
        headers[key] = f"{headers[key]}, {value}" if key in headers else value
    headers.setdefault("user-agent", "zitadel-auth-python")
    outgoing = _Request(
        request.url,
        data=request.body if request.body or request.method in ("POST", "PUT", "PATCH") else None,
        headers=headers,
        method=request.method,
    )
    outgoing.deadline = time.monotonic() + timeout
    try:
        try:
            answer: Any = _OPENER.open(outgoing, timeout=timeout)
        except urllib.error.HTTPError as error:
            answer = error
        if _stays_open(request, answer.status, answer.headers.get("content-type")):
            headers_of = Headers(answer.headers.items())
            return Response(answer.status, headers_of, stream=_SocketStream(answer))
        with answer:
            chunks: list[bytes] = []
            size = 0
            while chunk := answer.read(65536):
                size += len(chunk)
                if size > MAX_ANSWER:
                    raise OSError("the answer is too large")
                chunks.append(chunk)
            return Response(answer.status, Headers(answer.headers.items()), b"".join(chunks))
    except (TimeoutError, urllib.error.URLError, http.client.HTTPException, ValueError) as error:
        raise OSError("the server is not reached") from error


def fetch(transport: Transport, request: Request, timeout: float) -> Response:
    """Sends a request and refuses a redirect, so that no token follows one."""
    answer = transport(request, timeout)
    if answer.status in REDIRECTS:
        raise OSError("a redirect is not followed")
    return answer
