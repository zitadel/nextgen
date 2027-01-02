"""Secrets and tokens, which never print their value."""

from __future__ import annotations

import hmac
from typing import NoReturn, Self

from zitadel_auth.failure.failure import config_invalid

_REDACTED = "[redacted]"


class ZitadelSecret:
    """A secret text. Only ``reveal`` gives it back."""

    __slots__ = ("__value",)

    def __init__(self, value: str) -> None:
        if not isinstance(value, str) or value == "":
            raise config_invalid("secret")
        object.__setattr__(self, "_ZitadelSecret__value", value)

    @classmethod
    def from_string(cls, value: str) -> Self:
        return cls(value)

    __value: str

    def reveal(self) -> str:
        return self.__value

    def __str__(self) -> str:
        return _REDACTED

    def __repr__(self) -> str:
        return _REDACTED

    def __format__(self, spec: str) -> str:
        return _REDACTED

    def __setattr__(self, name: str, value: object) -> NoReturn:
        raise AttributeError("a secret cannot be changed")

    def __eq__(self, other: object) -> bool:
        if not isinstance(other, ZitadelSecret) or type(other) is not type(self):
            return NotImplemented
        return hmac.compare_digest(self.__value.encode(), other.reveal().encode())

    def __hash__(self) -> int:
        return hash((type(self), self.__value))

    def __reduce__(self) -> NoReturn:
        raise TypeError("a secret cannot be serialized")


class ZitadelAccessToken(ZitadelSecret):
    __slots__ = ()


class ZitadelRefreshToken(ZitadelSecret):
    __slots__ = ()


class ZitadelIdToken(ZitadelSecret):
    __slots__ = ()
