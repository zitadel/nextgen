"""Where the MCP client keeps its sealed records."""

from __future__ import annotations

import threading
from collections import OrderedDict
from typing import Protocol

from zitadel_auth.port.port import ZitadelClock, system_clock


class ZitadelTokenStore(Protocol):
    """``take`` gives a value to one caller only, also across processes."""

    def get(self, key: str) -> str | None: ...

    def put(self, key: str, value: str, life_seconds: float) -> None: ...

    def take(self, key: str) -> str | None: ...


_MAX_RECORDS = 100_000
_MAX_RECORDS_PER_USER = 100


class ZitadelMemoryTokenStore:
    """For one process. Use a shared store when there is more than one.

    It keeps at most 100 records per user and 100000 in total; when a limit is
    reached, the oldest record is dropped.
    """

    def __init__(self, clock: ZitadelClock | None = None) -> None:
        self._entries: OrderedDict[str, tuple[str, float, str | None]] = OrderedDict()
        self._by_user: dict[str, OrderedDict[str, None]] = {}
        self._clock = clock or system_clock
        self._lock = threading.RLock()

    def get(self, key: str) -> str | None:
        with self._lock:
            entry = self._entries.get(key)
            if entry is None:
                return None
            if entry[1] <= self._clock.now():
                self._remove(key)
                return None
            return entry[0]

    def put(self, key: str, value: str, life_seconds: float) -> None:
        self._insert(None, key, value, life_seconds)

    def take(self, key: str) -> str | None:
        with self._lock:
            value = self.get(key)
            self._remove(key)
            return value

    def _put_owned(self, owner: str, key: str, value: str, life_seconds: float) -> None:
        self._insert(owner, key, value, life_seconds)

    def _insert(self, owner: str | None, key: str, value: str, life_seconds: float) -> None:
        with self._lock:
            self._remove(key)
            if owner is not None:
                owned = self._by_user.get(owner)
                if owned is not None and len(owned) >= _MAX_RECORDS_PER_USER:
                    self._remove(next(iter(owned)))
            if len(self._entries) >= _MAX_RECORDS:
                self._remove(next(iter(self._entries)))
            self._entries[key] = (value, self._clock.now() + life_seconds, owner)
            if owner is not None:
                self._by_user.setdefault(owner, OrderedDict())[key] = None

    def _remove(self, key: str) -> None:
        entry = self._entries.pop(key, None)
        if entry is None or entry[2] is None:
            return
        owned = self._by_user[entry[2]]
        del owned[key]
        if not owned:
            del self._by_user[entry[2]]
