"""The ports of the library and their in-memory forms: cache, locker, clock and services."""

from __future__ import annotations

import secrets
import threading
import time
from collections.abc import Callable, Iterator
from contextlib import AbstractContextManager, contextmanager
from dataclasses import dataclass, field
from typing import Literal, Protocol, TypeVar

from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.port.transport import Transport, urllib_transport
from zitadel_auth.telemetry.telemetry import publish_cache

T = TypeVar("T")


@dataclass(frozen=True)
class ZitadelQuota:
    """Who a key counts against, and how many keys that owner can hold."""

    owner: str
    limit: int


ZitadelAddOutcome = Literal["added", "present", "over_limit"]


class ZitadelCache(Protocol):
    """A cache that all processes of one application share.

    ``add_if_absent`` and ``add_within_limit`` are atomic.
    """

    def get(self, key: str) -> str | None: ...

    def put(self, key: str, value: str, life_seconds: float) -> None: ...

    def add_if_absent(self, key: str, life_seconds: float) -> bool: ...

    def add_within_limit(
        self, key: str, life_seconds: float, quota: ZitadelQuota
    ) -> ZitadelAddOutcome:
        """Adds the key if it is absent and its owner holds fewer unexpired keys than the limit.

        The checks and the add are one atomic step over all servers that share the cache. A key
        that is present answers ``present``, also at the limit. An unexpired key is never removed
        to make room.
        """
        ...


class ZitadelClock(Protocol):
    def now(self) -> float:
        """The unix time in seconds."""
        ...


class _SystemClock:
    def now(self) -> float:
        return time.time()


system_clock: ZitadelClock = _SystemClock()


class ZitadelLocker(Protocol):
    """A lock that holds one job per key at a time."""

    def lock(
        self, key: str, *, lease_seconds: float, wait_seconds: float
    ) -> AbstractContextManager[None]: ...


ZitadelRandom = Callable[[int], bytes]


@dataclass
class _Entry:
    value: str
    until: float
    marker: bool = False
    owner: str | None = None


@dataclass
class _Owned:
    """The keys of one owner, and the earliest time at which one of them can expire."""

    soonest: float
    keys: set[str] = field(default_factory=set)


class ZitadelMemoryCache:
    """A cache of one process, with a limit. Replay markers are never evicted.

    Keep ``max_entries`` well above the limit of one owner.
    """

    def __init__(self, *, max_entries: int = 100_000, clock: ZitadelClock = system_clock) -> None:
        if type(max_entries) is not int or max_entries < 1:
            raise config_invalid("maxEntries")
        self._entries: dict[str, _Entry] = {}
        self._owners: dict[str, _Owned] = {}
        self._max = max_entries
        self._clock = clock
        self._guard = threading.Lock()

    def get(self, key: str) -> str | None:
        with self._guard:
            entry = self._live(key)
            return None if entry is None else entry.value

    def put(self, key: str, value: str, life_seconds: float) -> None:
        with self._guard:
            self._delete(key)
            self._sweep()
            if len(self._entries) >= self._max:
                self._evict_value()
            self._entries[key] = _Entry(value, self._clock.now() + life_seconds)

    def add_if_absent(self, key: str, life_seconds: float) -> bool:
        with self._guard:
            if self._live(key) is not None:
                return False
            self._mark(key, life_seconds)
            return True

    def add_within_limit(
        self, key: str, life_seconds: float, quota: ZitadelQuota
    ) -> ZitadelAddOutcome:
        with self._guard:
            if self._live(key) is not None:
                return "present"
            if self._held(quota) >= quota.limit:
                return "over_limit"
            self._mark(key, life_seconds, quota.owner)
            return "added"

    def _mark(self, key: str, life_seconds: float, owner: str | None = None) -> None:
        """Stores a marker, or refuses when the whole cache is full."""
        self._sweep()
        if len(self._entries) >= self._max:
            raise ZitadelAuthError("store_unavailable")
        until = self._clock.now() + life_seconds
        self._entries[key] = _Entry("", until, marker=True, owner=owner)
        if owner is not None:
            owned = self._owners.setdefault(owner, _Owned(until))
            owned.keys.add(key)
            owned.soonest = min(owned.soonest, until)

    def _held(self, quota: ZitadelQuota) -> int:
        """The unexpired keys of the owner.

        They are read one by one only when the limit is reached and one of them can have expired.
        """
        owned = self._owners.get(quota.owner)
        if owned is None:
            return 0
        if len(owned.keys) >= quota.limit and owned.soonest <= self._clock.now():
            left = [entry.until for key in list(owned.keys) if (entry := self._live(key))]
            owned.soonest = min(left, default=owned.soonest)
        return len(owned.keys)

    def _delete(self, key: str) -> None:
        """Drops an entry, also from the keys of its owner."""
        entry = self._entries.pop(key, None)
        if entry is None or entry.owner is None:
            return
        owned = self._owners[entry.owner]
        owned.keys.discard(key)
        if not owned.keys:
            del self._owners[entry.owner]

    def _live(self, key: str) -> _Entry | None:
        entry = self._entries.get(key)
        if entry is not None and entry.until <= self._clock.now():
            self._delete(key)
            return None
        return entry

    def _evict_value(self) -> None:
        for key, entry in self._entries.items():
            if not entry.marker:
                self._delete(key)
                return
        raise ZitadelAuthError("store_unavailable")

    def _sweep(self) -> None:
        if len(self._entries) >= self._max:
            for key in list(self._entries):
                self._live(key)


class ZitadelMemoryLocker:
    """A locker of one process."""

    def __init__(self) -> None:
        self._locks: dict[str, tuple[threading.Lock, int]] = {}
        self._guard = threading.Lock()

    @contextmanager
    def lock(self, key: str, *, lease_seconds: float, wait_seconds: float) -> Iterator[None]:
        with self._guard:
            lock, holders = self._locks.get(key, (threading.Lock(), 0))
            self._locks[key] = (lock, holders + 1)
        taken = False
        try:
            taken = lock.acquire(timeout=max(wait_seconds, 0))
            if not taken:
                raise ZitadelAuthError("try_again")
            yield
        finally:
            if taken:
                lock.release()
            with self._guard:
                lock, holders = self._locks[key]
                if holders <= 1:
                    del self._locks[key]
                else:
                    self._locks[key] = (lock, holders - 1)


class _Counted:
    """Reports lookups and repeated proofs. Only the kind in the key is read."""

    def __init__(self, cache: ZitadelCache) -> None:
        self._cache = cache

    def get(self, key: str) -> str | None:
        value = self._cache.get(key)
        parts = key.split(":")
        if parts[0] == "zitadel" and len(parts) > 1:
            publish_cache(parts[1], "miss" if value is None else "hit")
        return value

    def put(self, key: str, value: str, life_seconds: float) -> None:
        self._cache.put(key, value, life_seconds)

    def add_if_absent(self, key: str, life_seconds: float) -> bool:
        added = self._cache.add_if_absent(key, life_seconds)
        parts = key.split(":")
        if not added and len(parts) > 2 and parts[1] == "replay":
            publish_cache(parts[2], "repeated")
        return added

    def add_within_limit(
        self, key: str, life_seconds: float, quota: ZitadelQuota
    ) -> ZitadelAddOutcome:
        outcome = self._cache.add_within_limit(key, life_seconds, quota)
        parts = key.split(":")
        if outcome == "present" and len(parts) > 2 and parts[1] == "replay":
            publish_cache(parts[2], "repeated")
        return outcome


@dataclass(frozen=True)
class ZitadelServices:
    """What the parts of the library call out to. Each one can be replaced."""

    transport: Transport
    clock: ZitadelClock
    random: ZitadelRandom
    cache: ZitadelCache
    locker: ZitadelLocker
    timeout: float
    wait_until: Callable[[Callable[[], object]], None] | None = field(default=None)


def create_services(
    *,
    transport: Transport | None = None,
    clock: ZitadelClock | None = None,
    random: ZitadelRandom | None = None,
    cache: ZitadelCache | None = None,
    locker: ZitadelLocker | None = None,
    timeout: float = 10.0,
    wait_until: Callable[[Callable[[], object]], None] | None = None,
) -> ZitadelServices:
    clock = clock or system_clock
    return ZitadelServices(
        transport=transport or urllib_transport,
        clock=clock,
        random=random or secrets.token_bytes,
        cache=_Counted(ZitadelMemoryCache(clock=clock) if cache is None else cache),
        locker=locker or ZitadelMemoryLocker(),
        timeout=timeout,
        wait_until=wait_until,
    )
