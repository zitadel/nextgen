import contextlib
import socket
import threading
import time

import pytest

from zitadel_auth.port.transport import Request, urllib_transport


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
