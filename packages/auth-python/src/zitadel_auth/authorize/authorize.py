"""The steps of an authorization request and of its answer."""

from __future__ import annotations

import hashlib
import hmac
import secrets
from collections.abc import Mapping, Sequence
from dataclasses import dataclass, field, replace
from typing import Any, Protocol

from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.internal.text import b64url
from zitadel_auth.port.port import ZitadelRandom


@dataclass(frozen=True)
class ZitadelAuthorizeRequest:
    """``params`` are the query values, in order."""

    params: tuple[tuple[str, str], ...] = ()
    state: str | None = None
    nonce: str | None = None
    verifier: str | None = field(default=None, repr=False)

    def with_values(self, values: Mapping[str, str]) -> tuple[tuple[str, str], ...]:
        kept = tuple((k, v) for k, v in self.params if k not in values)
        return kept + tuple(values.items())


@dataclass(frozen=True)
class ZitadelAuthorizeAnswer:
    params: Mapping[str, Sequence[str]] = field(default_factory=dict)
    state: str = ""
    nonce: str = ""
    verifier: str = field(default="", repr=False)
    issuer: str = ""
    issuer_required: bool = False


class ZitadelAuthorizeStep(Protocol):
    def prepare(self, request: ZitadelAuthorizeRequest) -> ZitadelAuthorizeRequest: ...

    def accept(self, answer: ZitadelAuthorizeAnswer) -> ZitadelAuthorizeAnswer: ...


def random_value(random: ZitadelRandom) -> str:
    return b64url(random(32))


class ZitadelStateStep:
    def __init__(self, random: ZitadelRandom = secrets.token_bytes) -> None:
        self._random = random

    def prepare(self, request: ZitadelAuthorizeRequest) -> ZitadelAuthorizeRequest:
        state = random_value(self._random)
        nonce = random_value(self._random)
        return replace(
            request,
            state=state,
            nonce=nonce,
            params=request.with_values({"state": state, "nonce": nonce}),
        )

    def accept(self, answer: ZitadelAuthorizeAnswer) -> ZitadelAuthorizeAnswer:
        sent = ",".join(answer.params.get("state", ()))
        if not answer.state or not hmac.compare_digest(sent.encode(), answer.state.encode()):
            raise ZitadelAuthError("callback_invalid")
        return answer


class ZitadelPkceStep:
    def __init__(self, random: ZitadelRandom = secrets.token_bytes) -> None:
        self._random = random

    def prepare(self, request: ZitadelAuthorizeRequest) -> ZitadelAuthorizeRequest:
        verifier = random_value(self._random)
        challenge = b64url(hashlib.sha256(verifier.encode()).digest())
        return replace(
            request,
            verifier=verifier,
            params=request.with_values(
                {"code_challenge": challenge, "code_challenge_method": "S256"}
            ),
        )

    def accept(self, answer: ZitadelAuthorizeAnswer) -> ZitadelAuthorizeAnswer:
        if not answer.verifier:
            raise ZitadelAuthError("callback_invalid")
        return answer


class ZitadelIssuerStep:
    def prepare(self, request: ZitadelAuthorizeRequest) -> ZitadelAuthorizeRequest:
        return request

    def accept(self, answer: ZitadelAuthorizeAnswer) -> ZitadelAuthorizeAnswer:
        values = answer.params.get("iss")
        found = values[0] if values else None
        if answer.issuer_required if found is None else found != answer.issuer:
            raise ZitadelAuthError("issuer_mismatch")
        return answer


class ZitadelResourceStep:
    def __init__(self, resources: Sequence[str]) -> None:
        self._resources = tuple(resources)

    def prepare(self, request: ZitadelAuthorizeRequest) -> ZitadelAuthorizeRequest:
        added = tuple(("resource", str(r)) for r in self._resources)
        return replace(request, params=request.params + added)

    def accept(self, answer: ZitadelAuthorizeAnswer) -> ZitadelAuthorizeAnswer:
        return answer


@dataclass(frozen=True)
class ZitadelAssurance:
    """What a login must prove: a second factor, a recent login or an ``acr`` value."""

    mfa: bool = False
    max_age_seconds: int | None = None
    acr: tuple[str, ...] | None = None


def assurance_to_wire(assurance: ZitadelAssurance | None) -> dict[str, Any] | None:
    if assurance is None:
        return None
    wire: dict[str, Any] = {}
    if assurance.mfa:
        wire["mfa"] = True
    # The other libraries read a whole number.
    if assurance.max_age_seconds:
        wire["maxAgeSeconds"] = round(assurance.max_age_seconds)
    if assurance.acr:
        wire["acrValues"] = list(assurance.acr)
    return wire


def assurance_from_wire(wire: Mapping[str, Any] | None) -> ZitadelAssurance | None:
    wire = wire or {}
    mfa, age, acr = wire.get("mfa"), wire.get("maxAgeSeconds"), wire.get("acrValues")
    if not mfa and not age and not acr:
        return None
    return ZitadelAssurance(bool(mfa), age or None, tuple(acr) if acr else None)


def check_assurance(assurance: ZitadelAssurance) -> None:
    age = assurance.max_age_seconds
    if age is not None and not (type(age) is int and age > 0):
        raise config_invalid("maxAgeSeconds")


def meets_assurance(
    assurance: ZitadelAssurance,
    *,
    acr: str | None,
    amr: Sequence[str],
    auth_time: float | None,
    now: float,
    leeway_seconds: float,
    mfa_acr_values: Sequence[str],
) -> bool:
    if assurance.mfa and "mfa" not in amr and (acr is None or acr not in mfa_acr_values):
        return False
    if assurance.acr and (acr is None or acr not in assurance.acr):
        return False
    if assurance.max_age_seconds is None:
        return True
    return auth_time is not None and now - auth_time <= assurance.max_age_seconds + leeway_seconds


class ZitadelAssuranceStep:
    def __init__(self, assurance: ZitadelAssurance, mfa_acr_values: Sequence[str] = ("mfa",)):
        check_assurance(assurance)
        self._assurance = assurance
        self._mfa_acr_values = tuple(mfa_acr_values)

    def prepare(self, request: ZitadelAuthorizeRequest) -> ZitadelAuthorizeRequest:
        found = self._assurance
        values = found.acr or (self._mfa_acr_values if found.mfa else ())
        added: dict[str, str] = {}
        if found.max_age_seconds is not None:
            added["max_age"] = str(found.max_age_seconds)
        if values:
            added["acr_values"] = " ".join(values)
        return replace(request, params=request.with_values(added))

    def accept(self, answer: ZitadelAuthorizeAnswer) -> ZitadelAuthorizeAnswer:
        return answer
