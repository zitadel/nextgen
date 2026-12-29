import contextlib
import http.server
import socket
import threading
import time
from collections.abc import Iterator

import pytest

from zitadel_auth.port.transport import Headers, Request, fetch, urllib_transport


class _Echo(http.server.BaseHTTPRequestHandler):
    def do_GET(self) -> None:
        self.send_response(302)
        self.send_header("location", "/elsewhere")
        self.end_headers()

    def do_POST(self) -> None:
        body = self.rfile.read(int(self.headers.get("content-length", "0")))
        text = f"{self.headers.get('authorization', 'none')}:{body.decode()}".encode()
        self.send_response(201)
        self.send_header("content-type", "text/plain")
        self.send_header("x-echo", self.command)
        self.send_header("content-length", str(len(text)))
        self.end_headers()
        self.wfile.write(text)

    def log_message(self, format: str, *args: object) -> None:
        pass


@pytest.fixture(scope="module")
def base() -> Iterator[str]:
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), _Echo)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    yield f"http://127.0.0.1:{server.server_address[1]}"
    server.shutdown()
    server.server_close()


def _trickle(listener: socket.socket, head: bytes, rest: bytes, stop: threading.Event) -> None:
    connection, _ = listener.accept()
    with connection, contextlib.suppress(OSError):
        connection.recv(65536)
        connection.sendall(head)
        for byte in rest:
            if stop.wait(0.1):
                return
            connection.sendall(bytes([byte]))


def _one_deadline() -> None:
    # A server that sends one byte at a time never passes a timeout of one read.
    ok = b"HTTP/1.1 200 OK\r\ncontent-length: 100\r\n"
    for head, rest in ((b"", ok), (ok + b"\r\n", b"a" * 100)):
        with socket.create_server(("127.0.0.1", 0)) as listener:
            stop = threading.Event()
            server = threading.Thread(target=_trickle, args=(listener, head, rest, stop))
            server.start()
            url = f"http://127.0.0.1:{listener.getsockname()[1]}/"
            started = time.monotonic()
            with pytest.raises(OSError):
                urllib_transport(Request(url), 0.5)
            assert time.monotonic() - started < 2
            stop.set()
            server.join(5)


def _an_event_stream_outlives_the_deadline() -> None:
    head = b"HTTP/1.1 200 OK\r\ncontent-type: text/event-stream\r\nconnection: close\r\n\r\n"
    with socket.create_server(("127.0.0.1", 0)) as listener:
        stop = threading.Event()
        server = threading.Thread(target=_trickle, args=(listener, head, b"a" * 100, stop))
        server.start()
        url = f"http://127.0.0.1:{listener.getsockname()[1]}/"
        answer = urllib_transport(Request(url, live=True), 0.3)
        assert answer.stream is not None
        read, started = b"", time.monotonic()
        for chunk in answer.stream:
            read += chunk
            if len(read) >= 5:
                answer.stream.close()
        assert time.monotonic() - started > 0.3
        stop.set()
        server.join(5)


def test_UrllibTransportBoundsEachRead() -> None:
    _one_deadline()


def test_UrllibTransportKeepsAnEventStreamOpen() -> None:
    _an_event_stream_outlives_the_deadline()


def test_SendsTheRequestAndKeepsTheStatusHeadersAndBody(base: str) -> None:
    answer = urllib_transport(
        Request(f"{base}/token", "POST", Headers({"authorization": "Bearer t"}), b"grant"), 5
    )
    assert answer.status == 201
    assert answer.headers.get("x-echo") == "POST"
    assert answer.body == b"Bearer t:grant"


def test_FollowsNoRedirectWhenTheCallerAsksForManual(base: str) -> None:
    answer = urllib_transport(Request(f"{base}/redirect"), 5)
    assert answer.status == 302
    assert answer.headers.get("location") == "/elsewhere"


def test_RefusesARedirectWhenTheCallerAsksForError(base: str) -> None:
    with pytest.raises(OSError, match="redirect"):
        fetch(urllib_transport, Request(f"{base}/redirect"), 5)


def test_StopsTheCallWhenTheCallerAborts() -> None:
    with socket.create_server(("127.0.0.1", 0)) as listener:
        url = f"http://127.0.0.1:{listener.getsockname()[1]}/slow"
        with pytest.raises(OSError):
            urllib_transport(Request(url), 0.2)
