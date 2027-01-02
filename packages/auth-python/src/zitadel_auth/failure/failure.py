"""Every failure of the library: a closed list of codes, challenges and problem bodies."""

from __future__ import annotations

import json
import re
from collections.abc import Iterable, Mapping
from dataclasses import dataclass, field
from enum import StrEnum
from typing import Any

from zitadel_auth.port.transport import Headers, Response


class ZitadelErrorCode(StrEnum):
    """The closed list of error codes. It is equal in all Zitadel auth libraries."""

    ASSURANCE_REQUIRED = "assurance_required"
    CALLBACK_INVALID = "callback_invalid"
    CONFIG_INVALID = "config_invalid"
    CREDENTIAL_FAILED = "credential_failed"
    ISSUER_MISMATCH = "issuer_mismatch"
    ISSUER_NOT_ALLOWED = "issuer_not_allowed"
    LOGIN_REFUSED = "login_refused"
    LOGIN_REQUIRED = "login_required"
    PERMISSION_MISSING = "permission_missing"
    PROOF_INVALID = "proof_invalid"
    PROOF_LIMIT_REACHED = "proof_limit_reached"
    PROOF_REPEATED = "proof_repeated"
    RENEWAL_REFUSED = "renewal_refused"
    SERVER_REFUSED = "server_refused"
    SERVER_UNAVAILABLE = "server_unavailable"
    SESSION_TOO_LARGE = "session_too_large"
    STORE_UNAVAILABLE = "store_unavailable"
    TOKEN_EXPIRED = "token_expired"
    TOKEN_INVALID = "token_invalid"
    TRY_AGAIN = "try_again"
    WEBHOOK_INVALID = "webhook_invalid"


_STATUSES = {
    "assurance_required": 401,
    "callback_invalid": 400,
    "credential_failed": 503,
    "issuer_mismatch": 400,
    "login_refused": 403,
    "login_required": 401,
    "permission_missing": 403,
    "proof_invalid": 401,
    "proof_limit_reached": 429,
    "proof_repeated": 401,
    "server_refused": 502,
    "server_unavailable": 503,
    "store_unavailable": 503,
    "token_expired": 401,
    "token_invalid": 401,
    "try_again": 503,
    "webhook_invalid": 401,
}
_TEMPORARY = {
    "credential_failed",
    "proof_limit_reached",
    "server_unavailable",
    "store_unavailable",
    "try_again",
}


class ZitadelAuthError(Exception):
    """A failure of the library.

    The message holds only the code (and the setting of ``config_invalid``), so it
    never leaks a token, a secret or the ``error_description`` of the server.
    """

    def __init__(
        self,
        code: str,
        *,
        setting: str | None = None,
        login_url: str | None = None,
        cause: BaseException | None = None,
        standard: str | None = None,
        server_error: str | None = None,
        server_description: str | None = None,
        consent_url: str | None = None,
        consent_cause: str | None = None,
    ) -> None:
        self.code = ZitadelErrorCode(code)
        self.setting = setting
        self.login_url = login_url
        self.cause = cause
        self.standard = standard
        self.server_error = server_error
        self.server_description = server_description
        # The page where the user gives consent, and the reason, of a consent_required error.
        self.consent_url = consent_url
        self.consent_cause = consent_cause
        super().__init__(f"{self.code}{f' ({setting})' if setting is not None else ''}")
        if cause is not None:
            self.__cause__ = cause

    @property
    def http_status(self) -> int:
        """The HTTP status of an answer for this failure."""
        return _STATUSES.get(self.code, 500)

    @property
    def temporary(self) -> bool:
        """True means that the same call can work later."""
        return self.code in _TEMPORARY

    @staticmethod
    def has_code(value: object, code: str | None = None) -> bool:
        return isinstance(value, ZitadelAuthError) and (code is None or value.code == code)


def config_invalid(setting: str, cause: BaseException | None = None) -> ZitadelAuthError:
    return ZitadelAuthError("config_invalid", setting=setting, cause=cause)


# Every part after the name is optional, so a match never fails and never starts
# again inside the same text: a hostile header costs one pass.
_PARAMETER = re.compile(
    r'([A-Za-z0-9_.-]+)(?:\s*(=)\s*(?:"([^"\\]*(?:\\.[^"\\]*)*)("?)|([^\s,"]*)))?'
)


@dataclass(frozen=True, kw_only=True)
class ZitadelChallenge:
    """A ``WWW-Authenticate`` challenge, RFC 6750 and RFC 9470."""

    scheme: str = "Bearer"
    realm: str | None = None
    error: str | None = None
    error_description: str | None = None
    scope: tuple[str, ...] | None = None
    acr_values: tuple[str, ...] | None = None
    max_age_seconds: int | None = None
    resource_metadata: str | None = None
    algs: tuple[str, ...] | None = None

    @classmethod
    def parse(cls, headers: str | Iterable[str]) -> ZitadelChallenge | None:
        """The first Bearer or DPoP challenge of the header values, or None."""
        for header in [headers] if isinstance(headers, str) else headers:
            match = re.match(r"^\s*(\S+)\s*(.*)$", header, re.S)
            if match is None or match[1].lower() not in ("bearer", "dpop"):
                continue
            found: dict[str, str] = {}
            for one in _PARAMETER.finditer(match[2]):
                name, equals, quoted, closing, plain = one.groups()
                if equals is None:
                    continue
                # A quoted value that never ends is no value.
                value = re.sub(r"\\(.)", r"\1", quoted) if closing == '"' else (plain or "")
                found[name.lower()] = value

            def words(name: str, found: dict[str, str] = found) -> tuple[str, ...] | None:
                value = found.get(name)
                return None if value is None else tuple(value.split())

            age = found.get("max_age")
            return cls(
                scheme=match[1],
                realm=found.get("realm"),
                error=found.get("error"),
                error_description=found.get("error_description"),
                scope=words("scope"),
                acr_values=words("acr_values"),
                max_age_seconds=int(age) if age and re.fullmatch(r"[0-9]+", age) else None,
                resource_metadata=found.get("resource_metadata"),
                algs=words("algs"),
            )
        return None

    def __str__(self) -> str:
        pairs = [
            ("realm", self.realm),
            ("error", self.error),
            ("error_description", self.error_description),
            ("scope", None if self.scope is None else " ".join(self.scope)),
            ("acr_values", None if self.acr_values is None else " ".join(self.acr_values)),
            ("max_age", None if self.max_age_seconds is None else str(self.max_age_seconds)),
            ("resource_metadata", self.resource_metadata),
            ("algs", None if self.algs is None else " ".join(self.algs)),
        ]
        parts = []
        for name, value in pairs:
            if not value:
                continue
            if name == "max_age":  # RFC 9470 writes it without quotes.
                parts.append(f"{name}={value}")
                continue
            # A line break would end the header.
            clean = re.sub(r'(["\\])', r"\\\1", re.sub(r"[\r\n\0]", "", value))
            parts.append(f'{name}="{clean}"')
        return f"{self.scheme} {', '.join(parts)}" if parts else self.scheme


@dataclass(frozen=True, kw_only=True)
class ZitadelProblem:
    """The error body of RFC 9457."""

    title: str
    status: int
    type: str | None = None
    detail: str | None = None
    instance: str | None = None
    extensions: Mapping[str, Any] | None = field(default=None)

    def __post_init__(self) -> None:
        if type(self.status) is not int or not 400 <= self.status <= 599:
            raise config_invalid("status")
        if self.type == "":
            object.__setattr__(self, "type", None)

    def to_dict(self) -> dict[str, Any]:
        """The body, with the extensions as members of their own."""
        members = {
            "type": self.type,
            "title": self.title,
            "status": self.status,
            "detail": self.detail,
            "instance": self.instance,
        }
        return {**(self.extensions or {}), **{k: v for k, v in members.items() if v is not None}}

    def to_response(self, headers: Iterable[tuple[str, str]] = ()) -> Response:
        result = Response(
            self.status,
            Headers(headers),
            json.dumps(self.to_dict(), separators=(",", ":")).encode(),
        )
        result.headers.set("content-type", "application/problem+json")
        return result
