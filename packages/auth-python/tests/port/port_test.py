import contextlib
import socket
import threading
import time

import pytest
from helpers import code_of

from zitadel_auth.port.port import (
    ZitadelMemoryCache,
    ZitadelMemoryLocker,
    ZitadelQuota,
    create_services,
)
from zitadel_auth.port.web import Request, urllib_transport
from zitadel_auth.telemetry.telemetry import observe, subscribe_cache, subscribe_operations
from zitadel_auth.testkit.fakes import ZitadelFixedClock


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


def test_WithDefaults() -> None:
    _one_deadline()
    _an_event_stream_outlives_the_deadline()
    services = create_services()
    assert services.timeout == 10.0 and services.clock.now() > 0 and len(services.random(8)) == 8


def test_MemoryCacheExpires() -> None:
    clock = ZitadelFixedClock()
    cache = ZitadelMemoryCache(clock=clock)
    cache.put("k", "v", 10)
    clock.advance(9)
    assert cache.get("k") == "v"
    clock.advance(1)
    assert cache.get("k") is None


def test_MemoryCacheAddIfAbsent() -> None:
    cache = ZitadelMemoryCache()
    assert cache.add_if_absent("k", 10) and not cache.add_if_absent("k", 10)


def test_MemoryCacheRefusesWhenFull() -> None:
    cache = ZitadelMemoryCache(max_entries=1)
    assert cache.add_if_absent("marker", 10)
    assert code_of(lambda: cache.add_if_absent("other", 10)) == "store_unavailable"
    assert code_of(lambda: cache.put("value", "v", 10)) == "store_unavailable"


def test_MemoryCacheLimitsAnOwner_refuses_a_new_key_at_the_limit_and_still_finds_a_used_one() -> (
    None
):
    cache = ZitadelMemoryCache()
    quota = ZitadelQuota("alice", 2)
    assert cache.add_within_limit("a", 10, quota) == "added"
    assert cache.add_within_limit("b", 10, quota) == "added"
    assert cache.add_within_limit("c", 10, quota) == "over_limit"
    assert cache.add_within_limit("a", 10, quota) == "present"


def test_MemoryCacheLimitsAnOwner_does_not_limit_another_owner() -> None:
    cache = ZitadelMemoryCache()
    cache.add_within_limit("a", 10, ZitadelQuota("alice", 1))
    assert cache.add_within_limit("b", 10, ZitadelQuota("bob", 1)) == "added"


def test_MemoryCacheLimitsAnOwner_frees_room_as_keys_expire() -> None:
    clock = ZitadelFixedClock()
    cache = ZitadelMemoryCache(clock=clock)
    quota = ZitadelQuota("alice", 2)
    cache.add_within_limit("a", 1, quota)
    cache.add_within_limit("b", 5, quota)
    clock.advance(1)
    assert cache.add_within_limit("c", 10, quota) == "added"
    assert cache.add_within_limit("d", 10, quota) == "over_limit"
    clock.advance(4)
    assert cache.add_within_limit("d", 10, quota) == "added"


def test_MemoryCacheLimitsAnOwner_fails_closed_when_the_whole_cache_is_full() -> None:
    cache = ZitadelMemoryCache(max_entries=1)
    quota = ZitadelQuota("alice", 2)
    cache.add_within_limit("a", 10, quota)
    assert code_of(lambda: cache.add_within_limit("b", 10, quota)) == "store_unavailable"


def test_MemoryCacheLimitsAnOwner_counts_a_present_key_as_a_repeated_proof() -> None:
    seen: list[tuple[str, str]] = []
    stop = subscribe_cache(lambda kind, result: seen.append((kind, result)))
    cache = create_services().cache
    quota = ZitadelQuota("alice", 1)
    try:
        cache.add_within_limit("zitadel:replay:dpop:x", 60, quota)
        cache.add_within_limit("zitadel:replay:dpop:x", 60, quota)
        cache.add_within_limit("zitadel:replay:dpop:y", 60, quota)
    finally:
        stop()
    assert seen == [("dpop", "repeated")]


def _take(locker: ZitadelMemoryLocker, wait: float) -> None:
    with locker.lock("k", lease_seconds=1, wait_seconds=wait):
        pass


def test_MemoryLockerRunsOneAtATime() -> None:
    locker = ZitadelMemoryLocker()
    order: list[str] = []
    with locker.lock("k", lease_seconds=1, wait_seconds=1):
        other = threading.Thread(target=lambda: (_take(locker, 5), order.append("second")))
        other.start()
        order.append("first")
    other.join()
    assert order == ["first", "second"]


def test_MemoryLockerWaiterGivesUp() -> None:
    locker = ZitadelMemoryLocker()
    with locker.lock("k", lease_seconds=1, wait_seconds=1):
        assert code_of(lambda: _take(locker, 0.01)) == "try_again"
    _take(locker, 0.01)


def test_Observe() -> None:
    seen: list[str] = []

    class Listener:
        def __init__(self, name: str) -> None:
            self.name = name

        def __enter__(self) -> None:
            seen.append(self.name)

        def __exit__(self, *args: object) -> None:
            seen.append("end")

    unsubscribe = subscribe_operations(lambda name, attributes: Listener(name))
    cache_seen: list[tuple[str, str]] = []
    stop = subscribe_cache(lambda kind, result: cache_seen.append((kind, result)))
    try:
        with observe("op"):
            pass
        create_services().cache.get("zitadel:metadata:x")
    finally:
        for off in (unsubscribe, stop):
            if callable(off):
                off()
    assert seen == ["op", "end"] and cache_seen == [("metadata", "miss")]
