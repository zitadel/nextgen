"""A JSON-RPC message, read so that the server cannot read it another way."""

from __future__ import annotations

import json
import math
import re
from typing import Any

OPEN = frozenset(
    (
        "initialize",
        "ping",
        "server/discover",
        "tools/list",
        "prompts/list",
        "resources/list",
        "resources/templates/list",
    )
)
_PROTOCOL_KEYS = (
    "jsonrpc",
    "id",
    "method",
    "params",
    "name",
    "uri",
    "arguments",
    "ref",
    "type",
    "result",
    "error",
)
# Long s and the Kelvin sign fold to ASCII letters in some parsers.
_LOOKALIKE = re.compile("[\u017f\u212a]")
_MAX_DEPTH = 64
_EXACT = 2**53

# list method: (result field, rules list, name key)
LISTINGS: dict[str, tuple[str, str, str]] = {
    "tools/list": ("tools", "tools", "name"),
    "prompts/list": ("prompts", "prompts", "name"),
    "resources/list": ("resources", "resources", "uri"),
    "resources/templates/list": ("resourceTemplates", "resources", "uriTemplate"),
}


def fold(key: str) -> str:
    return key.upper().lower()


def record(value: Any) -> dict[str, Any]:
    return value if isinstance(value, dict) else {}


class _Pairs(list[tuple[str, Any]]):
    pass


def _refuse(_: str) -> Any:
    raise ValueError("not JSON")


class _Lossy(float):
    """A number that a reader of 64-bit floating point numbers takes for another one."""


def _decimal(text: str) -> tuple[str, int]:
    """The value of a number as its significant digits and power of ten."""
    mantissa, _, power = text.lstrip("-").lower().partition("e")
    whole, _, fraction = mantissa.partition(".")
    digits = (whole + fraction).lstrip("0")
    significant = digits.rstrip("0")
    if not significant:
        return "", 0
    return significant, int(power or "0") - len(fraction) + len(digits) - len(significant)


def _float(text: str) -> float:
    value = float(text)
    lossy = not math.isfinite(value) or _decimal(text) != _decimal(repr(value))
    return _Lossy(value) if lossy else value


def _build(value: Any, depth: int, in_arguments: bool, in_params: bool = False) -> Any:
    if isinstance(value, _Pairs):
        if depth >= _MAX_DEPTH:
            raise ValueError("too deep")
        out: dict[str, Any] = {}
        seen: set[str] = set()
        for key, item in value:
            folded = fold(key)
            if folded in seen or _LOOKALIKE.search(key):
                raise ValueError("repeated key")
            seen.add(folded)
            if not in_arguments and key != folded and folded in _PROTOCOL_KEYS:
                raise ValueError("key in another case")
            out[key] = _build(
                item, depth + 1, in_arguments or key == "arguments", in_params or key == "params"
            )
        return out
    if isinstance(value, list):
        if depth >= _MAX_DEPTH:
            raise ValueError("too deep")
        return [_build(item, depth + 1, in_arguments, in_params) for item in value]
    if in_params and (type(value) is _Lossy or (type(value) is int and abs(value) > _EXACT)):
        raise ValueError("number that loses digits")
    return value


def _members(value: Any, strings: tuple[str, ...]) -> dict[str, Any]:
    if value is None:
        return {}
    if not isinstance(value, dict):
        raise ValueError("not an object")
    for key in strings:
        if value.get(key) is not None and not isinstance(value[key], str):
            raise ValueError(f"{key} is not a text")
    return value


def parse_strict(text: str) -> Any:
    """Refuses repeated keys, other letter cases and lossy numbers. Raises ValueError."""
    try:
        raw = json.loads(text, object_pairs_hook=_Pairs, parse_constant=_refuse, parse_float=_float)
        value = _build(raw, 0, False)
    except RecursionError:
        raise ValueError("too deep") from None
    if value is None:
        raise ValueError("not a message")
    message = _members(value, ("method",))
    read = _members(message.get("params"), ("name", "uri"))
    _members(read.get("arguments"), ())
    _members(read, ("taskId",))
    named = read
    if message.get("method") == "completion/complete":
        named = _members(read.get("ref"), ("type", "name", "uri"))
    if re.search("[\ud800-\udfff\ufffd]", f"{named.get('name') or ''}{named.get('uri') or ''}"):
        raise ValueError("broken text")
    return value
