"""The shared vectors of every Zitadel library, read where they are."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

from zitadel_auth.port.web import Headers, Response

DIRECTORY = Path(__file__).resolve().parents[2] / "auth-testdata" / "vectors"


RECORD = Path(__file__).resolve().parents[1] / "test-output" / "vectors.txt"

# The cases that the running test read. They are recorded when it passes.
reached: set[str] = set()
# The id of every case, by the object that holds it.
identities: dict[int, str] = {}


class Cases(list):  # type: ignore[type-arg]
    """A shared list. Each case that is read counts as run by the test that reads it."""

    def __init__(self, section: str, items: list[Any]) -> None:
        super().__init__(items)
        self.ids = [
            f"{section}/{one['name'] if isinstance(one, dict) and 'name' in one else index}"
            for index, one in enumerate(items)
        ]
        for one, identity in zip(items, self.ids, strict=True):
            if isinstance(one, dict | list):
                identities[id(one)] = identity

    def __iter__(self) -> Any:
        for identity, one in zip(self.ids, list.__iter__(self), strict=True):
            reached.add(identity)
            yield one

    def __getitem__(self, index: Any) -> Any:
        found = list.__getitem__(self, index)
        reached.update([self.ids[index]] if isinstance(index, int) else self.ids[index])
        return found


# Lists that are data and not cases, as layout.json of auth-testdata names them.
_LAYOUT = DIRECTORY.parent / "layout.json"
_DATA = set(json.loads(_LAYOUT.read_text("utf-8")).get("vectorData", {}))


def _wrap(value: Any, file: str, section: str) -> Any:
    if isinstance(value, list):
        if f"{file}#{section}" in _DATA:
            return value
        return Cases(f"{file}#{section}", value)
    if isinstance(value, dict):
        for key, child in value.items():
            value[key] = _wrap(child, file, f"{section}.{key}" if section else key)
    return value


def passed(line: str) -> None:
    RECORD.parent.mkdir(exist_ok=True)
    with RECORD.open("a", encoding="utf-8") as out:
        out.write(line + "\n")


_LOADED: dict[str, Any] = {}


def load(name: str) -> Any:
    if name not in _LOADED:
        text = (DIRECTORY / f"{name}.json").read_text("utf-8")
        _LOADED[name] = _wrap(json.loads(text), f"{name}.json", "")
    return _LOADED[name]


class Clock:
    def __init__(self, now: float) -> None:
        self.time = now

    def now(self) -> float:
        return self.time


def json_response(body: Any, status: int = 200) -> Response:
    return Response(
        status, Headers({"content-type": "application/json"}), json.dumps(body).encode()
    )
