"""The shared vectors of every Zitadel library, read where they are."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

from zitadel_auth.port.web import Headers, Response

DIRECTORY = Path(__file__).resolve().parents[2] / "auth-testdata" / "vectors"


def load(name: str) -> Any:
    return json.loads((DIRECTORY / f"{name}.json").read_text("utf-8"))


class Clock:
    def __init__(self, now: float) -> None:
        self.time = now

    def now(self) -> float:
        return self.time


def json_response(body: Any, status: int = 200) -> Response:
    return Response(
        status, Headers({"content-type": "application/json"}), json.dumps(body).encode()
    )
