"""Typed identifiers, so that a user ID is never passed where a client ID belongs."""

from __future__ import annotations

import re
from dataclasses import dataclass
from typing import Self
from urllib.parse import urlsplit

from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.internal.text import is_secure_url


class _Text(str):
    """A string with a kind. The text stays exactly as written."""

    _field: str = ""

    @classmethod
    def from_string(cls, value: str) -> Self:
        if not isinstance(value, str) or value == "" or not cls._valid(value):
            raise config_invalid(cls._field)
        return cls(cls._normalize(value))

    @classmethod
    def _valid(cls, value: str) -> bool:
        return True

    @classmethod
    def _normalize(cls, value: str) -> str:
        return value


class ZitadelAudience(_Text):
    _field = "audience"


class ZitadelClientId(_Text):
    _field = "clientId"


class ZitadelIdpId(_Text):
    _field = "idpId"


class ZitadelKeyId(_Text):
    _field = "keyId"


class ZitadelProjectId(_Text):
    _field = "projectId"


class ZitadelServerSessionId(_Text):
    _field = "serverSessionId"


class ZitadelSessionId(_Text):
    _field = "sessionId"


class ZitadelTeamId(_Text):
    _field = "teamId"


class ZitadelUserId(_Text):
    _field = "userId"


def _address_is_valid(value: str) -> bool:
    return (
        is_secure_url(value)
        and "@" not in urlsplit(value).netloc
        and value.strip() == value
        and "#" not in value
        and "?" not in value
    )


class ZitadelIssuer(_Text):
    """The address of the Zitadel instance: https, or http on a loopback host."""

    _field = "issuer"

    @classmethod
    def _valid(cls, value: str) -> bool:
        return _address_is_valid(value)


def without_default_port(address: str) -> str:
    """The address without the default port of its scheme, else unchanged."""
    return re.sub(
        r"^(https://[^/?#]*):443(?=[/?#]|$)|^(http://[^/?#]*):80(?=[/?#]|$)",
        lambda m: m[1] or m[2],
        address,
        flags=re.I,
    )


class ZitadelResourceUrl(_Text):
    """The address of one API, which is also the audience of its tokens."""

    _field = "resourceUrl"

    @classmethod
    def _valid(cls, value: str) -> bool:
        return _address_is_valid(value)

    @classmethod
    def _normalize(cls, value: str) -> str:
        return without_default_port(value)


@dataclass(frozen=True)
class ZitadelRole:
    """One role. A role and a scope with the same name are different values."""

    value: str

    @classmethod
    def from_string(cls, value: str) -> ZitadelRole:
        if value == "":
            raise config_invalid("role")
        return cls(value)

    def __str__(self) -> str:
        return self.value


@dataclass(frozen=True)
class ZitadelScope:
    """One permission in a token."""

    value: str

    @classmethod
    def from_string(cls, value: str) -> ZitadelScope:
        if value == "" or re.search(r"\s", value):
            raise config_invalid("scope")
        return cls(value)

    def __str__(self) -> str:
        return self.value
