"""Small helpers that are not public: base64url, strict JSON and URL reading."""

from __future__ import annotations

import base64
import ipaddress
import json
import re
from typing import Any, NoReturn
from urllib.parse import quote, urlsplit

LOOPBACK = frozenset({"localhost", "127.0.0.1", "::1"})


def is_local_host(name: str) -> bool:
    """``localhost`` or a loopback address."""
    if name == "localhost":
        return True
    try:
        return ipaddress.ip_address(name).is_loopback
    except ValueError:
        return False


_B64 = re.compile(r"[A-Za-z0-9_-]*")


def b64url(value: bytes | str) -> str:
    raw = value.encode() if isinstance(value, str) else value
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode()


def from_b64url(value: str) -> bytes:
    """Only the canonical form without padding is read."""
    if not isinstance(value, str) or not _B64.fullmatch(value):
        raise ValueError("not base64url")
    raw = base64.urlsafe_b64decode(value + "=" * (-len(value) % 4))
    if b64url(raw) != value:
        raise ValueError("not base64url")
    return raw


def _refuse(_: str) -> NoReturn:
    raise ValueError("not JSON")


_MAX_DEPTH = 64
_STRING = re.compile(r'"(?:[^"\\]|\\.)*"?', re.S)


def _check_depth(text: str) -> None:
    depth = 0
    for char in _STRING.sub("", text):
        if char in "[{":
            depth += 1
            if depth > _MAX_DEPTH:
                raise ValueError("nested too deeply")
        elif char in "]}":
            depth -= 1


def parse_json(text: str | bytes) -> Any:
    """Strict JSON: UTF-8 only, no byte order mark and no NaN."""
    if isinstance(text, bytes):
        text = text.decode("utf-8")
    _check_depth(text)
    try:
        return json.loads(text, parse_constant=_refuse)
    except RecursionError as error:
        raise ValueError("nested too deeply") from error


def to_json(value: Any) -> str:
    """JSON as JavaScript writes it: no spaces, no ASCII escapes."""
    return json.dumps(value, separators=(",", ":"), ensure_ascii=False, allow_nan=False)


def parse_url(value: str) -> tuple[str, str, int | None] | None:
    """Scheme, host and port of an absolute http(s) address, or None."""
    if any(c in value for c in "\t\r\n ") or "\\" in value:
        return None
    try:
        parts = urlsplit(value)
        port = parts.port
    except ValueError:
        return None
    if parts.scheme.lower() not in ("http", "https") or not parts.hostname:
        return None
    return parts.scheme.lower(), parts.hostname.lower(), port


def is_secure_url(value: str) -> bool:
    """https, or http on a loopback host."""
    found = parse_url(value)
    return found is not None and (found[0] == "https" or found[1] in LOOPBACK)


def origin(value: str) -> str:
    """The scheme, host and port of an address, without the default port."""
    parts = urlsplit(value)
    host = (parts.hostname or "").lower()
    if ":" in host:
        host = f"[{host}]"
    scheme = parts.scheme.lower()
    port = parts.port
    if port is not None and port != {"http": 80, "https": 443}.get(scheme):
        host = f"{host}:{port}"
    return f"{scheme}://{host}"


_DOT = {".", "%2e"}
_DOTDOT = {"..", ".%2e", "%2e.", "%2e%2e"}
_PATH_SAFE = "!$&'()*+,-./:;=@[]^_|~%"
_QUERY_SAFE = "!$&()*+,-./:;=?@[\\]^_`{|}~%"


def normal_path(path: str) -> str:
    """The path as a browser sends it: dot segments resolved, other characters encoded."""
    out: list[str] = []
    segments = path.replace("\\", "/").split("/")[1:] if path else [""]
    for index, segment in enumerate(segments):
        last = index == len(segments) - 1
        read = segment.lower()
        if read in _DOTDOT:
            if out:
                out.pop()
            if last:
                out.append("")
        elif read in _DOT:
            if last:
                out.append("")
        else:
            out.append(quote(segment, safe=_PATH_SAFE))
    return "/" + "/".join(out)


def normal_query(query: str) -> str:
    return quote(query, safe=_QUERY_SAFE)


def host_of(value: str) -> str:
    """Host and port in lower case, without a default port."""
    return origin(value).split("://", 1)[1]
