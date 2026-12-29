import threading
from dataclasses import FrozenInstanceError

import pytest
from helpers import code_of

from zitadel_auth.port.port import (
    ZitadelMemoryCache,
    ZitadelMemoryLocker,
    ZitadelQuota,
    create_services,
)
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.telemetry.telemetry import observe, subscribe_cache, subscribe_operations
from zitadel_auth.testkit.fakes import ZitadelFixedClock


def test_FillsTheDefaultsAndFreezesTheResult() -> None:
    services = create_services()
    assert services.timeout == 10.0 and services.clock.now() > 0 and len(services.random(8)) == 8
    with pytest.raises(FrozenInstanceError):
        setattr(services, "timeout", 1.0)


def test_CreateServicesFreezesTheResult() -> None:
    services = create_services()
    name = "timeout"
    with pytest.raises(FrozenInstanceError):
        setattr(services, name, 1.0)


def test_KeepsWhatWasPassed() -> None:
    def transport(request: Request, timeout: float) -> Response:
        return Response(200, Headers(), b"")

    clock = ZitadelFixedClock()
    locker = ZitadelMemoryLocker()
    services = create_services(transport=transport, clock=clock, locker=locker, timeout=1.0)
    assert services.transport is transport
    assert services.clock is clock and services.locker is locker and services.timeout == 1.0


def test_ExpiresAnEntry() -> None:
    clock = ZitadelFixedClock()
    cache = ZitadelMemoryCache(clock=clock)
    cache.put("k", "v", 10)
    clock.advance(9)
    assert cache.get("k") == "v"
    clock.advance(1)
    assert cache.get("k") is None


def test_AddsOnlyIfAbsent() -> None:
    clock = ZitadelFixedClock()
    cache = ZitadelMemoryCache(clock=clock)
    assert cache.add_if_absent("k", 10) and not cache.add_if_absent("k", 10)
    clock.advance(11)
    assert cache.add_if_absent("k", 10)


def test_NeverEvictsAMarkerToMakeRoomForAValue() -> None:
    cache = ZitadelMemoryCache(max_entries=1)
    cache.add_if_absent("used", 10)
    assert code_of(lambda: cache.put("b", "2", 10)) == "store_unavailable"
    assert cache.add_if_absent("used", 10) is False


def test_MemoryCacheRefusesWhenFull() -> None:
    cache = ZitadelMemoryCache(max_entries=1)
    assert cache.add_if_absent("marker", 10)
    assert code_of(lambda: cache.add_if_absent("other", 10)) == "store_unavailable"
    assert code_of(lambda: cache.put("value", "v", 10)) == "store_unavailable"


def test_MemoryCacheAddsAgainAfterExpiry() -> None:
    clock = ZitadelFixedClock()
    cache = ZitadelMemoryCache(clock=clock)
    assert cache.add_if_absent("k", 10)
    assert not cache.add_if_absent("k", 10)
    clock.advance(11)
    assert cache.add_if_absent("k", 10)


def test_DropsTheOldestEntryOnPutButFailsClosedOnAdd() -> None:
    cache = ZitadelMemoryCache(max_entries=1)
    cache.put("a", "1", 10)
    assert code_of(lambda: cache.add_if_absent("b", 10)) == "store_unavailable"
    cache.put("b", "2", 10)
    assert cache.get("a") is None
    assert cache.get("b") == "2"


def test_FreesExpiredEntriesBeforeItRefuses() -> None:
    clock = ZitadelFixedClock()
    cache = ZitadelMemoryCache(max_entries=1, clock=clock)
    assert cache.add_if_absent("a", 1)
    clock.advance(2)
    assert cache.add_if_absent("b", 1)


def test_RefusesABadSize() -> None:
    assert code_of(lambda: ZitadelMemoryCache(max_entries=0)) == "config_invalid"


def test_RefusesANewKeyAtTheLimitAndStillFindsAUsedOne() -> None:
    cache = ZitadelMemoryCache()
    quota = ZitadelQuota("alice", 2)
    assert cache.add_within_limit("a", 10, quota) == "added"
    assert cache.add_within_limit("b", 10, quota) == "added"
    assert cache.add_within_limit("c", 10, quota) == "over_limit"
    assert cache.add_within_limit("a", 10, quota) == "present"


def test_DoesNotLimitAnotherOwner() -> None:
    cache = ZitadelMemoryCache()
    cache.add_within_limit("a", 10, ZitadelQuota("alice", 1))
    assert cache.add_within_limit("b", 10, ZitadelQuota("bob", 1)) == "added"


def test_FreesRoomAsKeysExpire() -> None:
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


def test_FailsClosedWhenTheWholeCacheIsFull() -> None:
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


def test_RunsOneJobAtATimeForAKey() -> None:
    locker = ZitadelMemoryLocker()
    order: list[str] = []
    with locker.lock("k", lease_seconds=1, wait_seconds=1):
        other = threading.Thread(target=lambda: (_take(locker, 5), order.append("second")))
        other.start()
        order.append("first")
    other.join()
    assert order == ["first", "second"]


def test_GivesTryAgainWhenTheWaitRunsOut() -> None:
    locker = ZitadelMemoryLocker()
    with locker.lock("k", lease_seconds=1, wait_seconds=1):
        assert code_of(lambda: _take(locker, 0.01)) == "try_again"
    _take(locker, 0.01)


def test_ReleasesTheLockWhenAJobFails() -> None:
    locker = ZitadelMemoryLocker()
    with (
        pytest.raises(RuntimeError, match="boom"),
        locker.lock("k", lease_seconds=1, wait_seconds=1),
    ):
        raise RuntimeError("boom")
    ran = False
    with locker.lock("k", lease_seconds=1, wait_seconds=0):
        ran = True
    assert ran


def test_RunsFiftyJobsOfOneKey() -> None:
    locker = ZitadelMemoryLocker()
    count = 0

    def job() -> None:
        nonlocal count
        with locker.lock("k", lease_seconds=1, wait_seconds=5):
            count += 1

    threads = [threading.Thread(target=job) for _ in range(50)]
    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()
    assert count == 50


def test_KeepsTheLockAfterAWaiterGivesUpOnTimeout() -> None:
    locker = ZitadelMemoryLocker()
    order: list[str] = []
    with locker.lock("k", lease_seconds=1, wait_seconds=1):
        assert code_of(lambda: _take(locker, 0.01)) == "try_again"
        later = threading.Thread(target=lambda: (_take(locker, 5), order.append("later")))
        later.start()
        assert order == []
    later.join()
    assert order == ["later"]


def test_RunsTheWorkUnchangedWhenNothingListens() -> None:
    with observe("zitadel.none", {"a": 1}) as seen:
        assert seen["a"] == 1


def test_PublishesTheOperationToAListener() -> None:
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
