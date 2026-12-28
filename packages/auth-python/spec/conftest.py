"""The library against the mock OAuth server in Docker: ``uv run pytest spec``."""

from __future__ import annotations

import subprocess
import sys
import time
import urllib.request
from collections.abc import Iterator
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).parent))

import fixture

_IMAGE = "ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5"
_CONFIG = Path(__file__).resolve().parents[2] / "auth-testdata" / "navikt" / "config.json"


def _docker(*args: str) -> str:
    return subprocess.run(["docker", *args], check=True, capture_output=True, text=True).stdout


@pytest.fixture(scope="session", autouse=True)
def mock_server() -> Iterator[str]:
    container = _docker(
        "run",
        "-d",
        "--rm",
        "-p",
        "127.0.0.1::8080",
        "-e",
        "JSON_CONFIG_PATH=/config.json",
        "-v",
        f"{_CONFIG}:/config.json:ro",
        _IMAGE,
    ).strip()
    try:
        port = _docker("port", container, "8080/tcp").splitlines()[0].rsplit(":", 1)[1]
        fixture.SERVER = f"http://127.0.0.1:{port}"
        deadline = time.monotonic() + 60
        while True:
            try:
                url = f"{fixture.SERVER}/zitadel/.well-known/openid-configuration"
                urllib.request.urlopen(url, timeout=2).close()
                break
            except OSError:
                if time.monotonic() > deadline:
                    raise
                time.sleep(0.3)
        yield fixture.SERVER
    finally:
        _docker("rm", "-f", container)
