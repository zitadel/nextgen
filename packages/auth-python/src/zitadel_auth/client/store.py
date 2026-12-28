"""Where the MCP client keeps its sealed records."""

from __future__ import annotations

import threading
from typing import Protocol

from zitadel_auth.port.port import ZitadelClock, system_clock


class ZitadelTokenStore(Protocol):
    """``take`` gives a value to one caller only, also across processes."""

    def get(self, key: str) -> str | None: ...

    def put(self, key: str, value: str, life_seconds: float) -> None: ...

    def take(self, key: str) -> str | None: ...


class ZitadelMemoryTokenStore:
    """For one process. Use a shared store when there is more than one."""

    def __init__(self, clock: ZitadelClock | None = None) -> None:
        self._entries: dict[str, tuple[str, float]] = {}
        self._clock = clock or system_clock
        self._lock = threading.RLock()

    def get(self, key: str) -> str | None:
        with self._lock:
            entry = self._entries.get(key)
            if entry is None:
                return None
            if entry[1] <= self._clock.now():
                del self._entries[key]
                return None
            return entry[0]

    def put(self, key: str, value: str, life_seconds: float) -> None:
        with self._lock:
            self._entries[key] = (value, self._clock.now() + life_seconds)

    def take(self, key: str) -> str | None:
        with self._lock:
            value = self.get(key)
            self._entries.pop(key, None)
            return value
