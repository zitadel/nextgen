"""The subset of CEL that the COAZ mappings use."""

from __future__ import annotations

import re
from collections.abc import Mapping
from dataclasses import dataclass
from typing import Any, Protocol

from zitadel_auth.failure.failure import config_invalid


@dataclass(frozen=True)
class ZitadelExpressionResult:
    present: bool
    value: Any = None


class ZitadelExpressionEvaluator(Protocol):
    def evaluate(self, expression: str, input: Mapping[str, Any]) -> ZitadelExpressionResult: ...


_QUOTED = re.compile(r"""'[^'\\]*'|"[^"\\]*\"""")
_NUMBER = re.compile(r"-?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?")
_PATH = re.compile(r"\$(token|params)((?:\.\??[A-Za-z_][A-Za-z0-9_]*)+)")
_KEYWORDS: dict[str, Any] = {"true": True, "false": False, "null": None}


class ZitadelCelSubset:
    def evaluate(self, expression: str, input: Mapping[str, Any]) -> ZitadelExpressionResult:
        if not expression.startswith("$"):
            return ZitadelExpressionResult(True, expression)
        if expression.startswith("$$"):
            return ZitadelExpressionResult(True, expression[1:])
        rest = expression[1:]
        if rest in _KEYWORDS:
            return ZitadelExpressionResult(True, _KEYWORDS[rest])
        if _QUOTED.fullmatch(rest):
            return ZitadelExpressionResult(True, rest[1:-1])
        if _NUMBER.fullmatch(rest):
            number = float(rest)
            return ZitadelExpressionResult(True, int(number) if number.is_integer() else number)
        found = _PATH.fullmatch(expression)
        if found is None:
            raise config_invalid("expression")
        value: Any = input.get(found[1])
        for step in found[2][1:].split("."):
            optional = step.startswith("?")
            name = step[1:] if optional else step
            if not isinstance(value, Mapping) or name not in value:
                if optional:
                    return ZitadelExpressionResult(False)
                raise config_invalid("expression")
            value = value[name]
        return ZitadelExpressionResult(True, value)


cel_subset: ZitadelExpressionEvaluator = ZitadelCelSubset()
