"""The SSRF rules: which addresses a server that a user names can have."""

from __future__ import annotations

import http.client
import ipaddress
import socket
import ssl
import time
from urllib.parse import urlsplit

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.transport import (
    MAX_ANSWER,
    Headers,
    Request,
    Response,
    _BoundedHttpsConnection,
    _SocketStream,
    _stays_open,
)

_PRIVATE_4 = tuple(
    ipaddress.ip_network(block)
    for block in (
        "0.0.0.0/8",
        "10.0.0.0/8",
        "100.64.0.0/10",
        "127.0.0.0/8",
        "169.254.0.0/16",
        "172.16.0.0/12",
        "192.0.0.0/24",
        "192.0.2.0/24",
        "192.88.99.0/24",
        "192.168.0.0/16",
        "198.18.0.0/15",
        "198.51.100.0/24",
        "203.0.113.0/24",
        "224.0.0.0/3",
    )
)
_GLOBAL_6 = ipaddress.ip_network("2000::/3")
_PRIVATE_6 = tuple(
    ipaddress.ip_network(block)
    for block in ("2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20")
)


def is_private_address(address: str) -> bool:
    """True for every address that is not a public one, and for text that is no address."""
    try:
        parsed = ipaddress.ip_address(address.strip("[]").split("%")[0])
    except ValueError:
        return True
    if isinstance(parsed, ipaddress.IPv4Address):
        return any(parsed in block for block in _PRIVATE_4)
    return parsed not in _GLOBAL_6 or any(parsed in block for block in _PRIVATE_6)


def resolve_host(host: str) -> list[str]:
    return [str(found[4][0]) for found in socket.getaddrinfo(host, None, type=socket.SOCK_STREAM)]


class _Pinned(_BoundedHttpsConnection):
    """Connects to the address that was checked, with the TLS name of the host."""

    def __init__(self, host: str, port: int, address: str, timeout: float) -> None:
        deadline = time.monotonic() + timeout
        context = ssl.create_default_context()
        super().__init__(host, port, context=context, deadline=deadline)
        dial = self._create_connection
        self._create_connection = lambda _, *more: dial((address, port), *more)


def checked_transport(request: Request, timeout: float) -> Response:
    """Resolves once, refuses private addresses, and follows no redirect."""
    url = urlsplit(request.url)
    host = url.hostname or ""
    try:
        addresses = resolve_host(host)
    except OSError:
        raise ZitadelAuthError("server_refused") from None
    if url.scheme != "https" or not addresses or any(map(is_private_address, addresses)):
        raise ZitadelAuthError("server_refused")
    connection = _Pinned(host, url.port or 443, addresses[0], timeout)
    streaming = False
    try:
        headers = {name: value for name, value in request.headers}
        headers.setdefault("user-agent", "zitadel-auth-python")
        path = (url.path or "/") + (f"?{url.query}" if url.query else "")
        connection.request(request.method, path, request.body or None, headers)
        answer = connection.getresponse()
        if _stays_open(request, answer.status, answer.getheader("content-type")):
            events = _SocketStream(answer)
            # Closing the connection would close the answer too.
            streaming = True
            if connection.sock is not None:
                # The reference of the reader keeps the socket open until the stream ends.
                connection.sock.close()
                connection.sock = None
            return Response(answer.status, Headers(answer.getheaders()), stream=events)
        body = answer.read(MAX_ANSWER + 1)
        if len(body) > MAX_ANSWER:
            raise OSError("the answer is too large")
        return Response(answer.status, Headers(answer.getheaders()), body)
    except (http.client.HTTPException, ValueError) as error:
        raise OSError("the server is not reached") from error
    finally:
        if not streaming:
            connection.close()
