"""HTTP message signatures (RFC 9421) on the request of an API."""

from __future__ import annotations

import base64
import binascii
import hashlib
import json
import re
import secrets
from collections.abc import Mapping, Sequence
from dataclasses import replace
from typing import Any, Protocol
from urllib.parse import urlsplit

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.internal.text import b64url, host_of, normal_path, normal_query
from zitadel_auth.jose.jose import (
    STANDARD_ALGORITHMS,
    ZitadelPublicKey,
    ZitadelSigner,
    ZitadelThumbprint,
)
from zitadel_auth.port.port import ZitadelClock, ZitadelMemoryCache, ZitadelRandom, system_clock
from zitadel_auth.port.transport import Headers, Request
from zitadel_auth.proof.replay import ZitadelReplayGuard

_MAX_BODY = 1 << 20
# The most parts that one signature covers, and the most bytes that are signed.
_MAX_COMPONENTS = 32
_MAX_BASE = 64 << 10
_LABEL = "sig1"
_STANDARD = "RFC 9421"
_HTTP_ALGORITHMS = {
    "RS256": "rsa-v1_5-sha256",
    "ES256": "ecdsa-p256-sha256",
    "ES384": "ecdsa-p384-sha384",
    "EdDSA": "ed25519",
}
# The methods whose body is signed also when it is empty.
_WITH_BODY = ("POST", "PUT", "PATCH")


class ZitadelProofSender(Protocol):
    def prove(
        self, request: Request, token: ZitadelAccessToken | None, nonce: str | None
    ) -> Request: ...


class ZitadelProofChecker(Protocol):
    """Checks that the caller holds a key. ``binds_key`` says it compares the ``cnf`` claim."""

    binds_key: bool

    def check(self, request: Request, claims: Mapping[str, Any]) -> Headers: ...


def _invalid() -> ZitadelAuthError:
    return ZitadelAuthError("proof_invalid", standard=_STANDARD)


def _digest(data: bytes) -> str:
    return f"sha-256=:{base64.b64encode(hashlib.sha256(data).digest()).decode()}:"


def _quote(text: str) -> str:
    return json.dumps(text, ensure_ascii=False)


def _component(request: Request, name: str) -> str | None:
    url = urlsplit(request.url)
    if name == "@method":
        return request.method
    if name == "@authority":
        return host_of(request.url)
    if name == "@path":
        return normal_path(url.path)
    if name == "@query":
        return f"?{normal_query(url.query)}"
    if name.startswith("@"):
        return None
    value = request.headers.get(name)
    return None if value is None else value.strip()


def _base(request: Request, names: Sequence[str], params: str) -> bytes | None:
    text = ""
    for name in names:
        value = _component(request, name)
        if value is None:
            return None
        text += f"{_quote(name)}: {value}\n"
        if len(text) > _MAX_BASE:
            return None
    data = f'{text}"@signature-params": {params}'.encode("utf-8", "surrogatepass")
    return None if len(data) > _MAX_BASE else data


class ZitadelHttpSignatureSender:
    """Signs each request with a key of the application."""

    def __init__(
        self,
        signer: ZitadelSigner,
        *,
        tag: str | None = None,
        clock: ZitadelClock = system_clock,
        random: ZitadelRandom = secrets.token_bytes,
    ) -> None:
        if signer is None:
            raise config_invalid("signer")
        self._signer = signer
        self._tag = tag
        self._clock = clock
        self._random = random

    def prove(
        self, request: Request, token: ZitadelAccessToken | None, nonce: str | None = None
    ) -> Request:
        if len(request.body) > _MAX_BODY:
            raise _invalid()
        data = request.body if request.body or request.method in _WITH_BODY else None
        out = replace(request, headers=request.headers.copy())
        names = ["@method", "@authority", "@path", "@query"]
        if token is not None:
            out.headers.set("authorization", f"Bearer {token.reveal()}")
            names.append("authorization")
        if data is not None:
            out.headers.set("content-digest", _digest(data))
            names.append("content-digest")
        key = self._signer.public_key()
        algorithm = _HTTP_ALGORITHMS.get(key.algorithm)
        if algorithm is None:
            raise config_invalid("signer")
        created = int(self._clock.now())
        # Without it, two equal requests of one second look like a replay.
        once = nonce or b64url(self._random(16))
        params = (
            f"({' '.join(_quote(n) for n in names)});created={created}"
            f";keyid={_quote(str(key.key_id or ''))};alg={_quote(algorithm)};nonce={_quote(once)}"
        )
        if self._tag is not None:
            params += f";tag={_quote(self._tag)}"
        signed = _base(out, names, params)
        if signed is None:
            raise ZitadelAuthError("credential_failed")
        try:
            signature = self._signer.sign(signed)
        except Exception as cause:
            raise ZitadelAuthError("credential_failed", cause=cause) from cause
        out.headers.set("signature-input", f"{_LABEL}={params}")
        out.headers.set("signature", f"{_LABEL}=:{base64.b64encode(signature).decode()}:")
        return out


def _unquote(value: str) -> str | None:
    if not value.startswith('"'):
        return value
    try:
        found = json.loads(value)
    except ValueError:
        return None
    return found if isinstance(found, str) else None


def _parse_input(header: str | None) -> tuple[str, list[str], dict[str, str]] | None:
    if header is None or not header.startswith(f"{_LABEL}=("):
        return None
    raw = header[len(_LABEL) + 1 :]
    end = raw.find(")")
    if end < 0:
        return None
    names: list[str] = []
    for item in filter(None, raw[1:end].split(" ")):
        name = _unquote(item) if item.startswith('"') else None
        if name is None:
            return None
        names.append(name)
    # A name that is covered twice makes a large text from a small request.
    if len(names) > _MAX_COMPONENTS or len({n.lower() for n in names}) != len(names):
        return None
    params: dict[str, str] = {}
    for item in raw[end + 1 :].removeprefix(";").split(";"):
        name, equals, value = item.partition("=")
        if not equals:
            return None
        numeric = name in ("created", "expires")
        unquoted = None if numeric else _unquote(value)
        params[name] = value if unquoted is None else unquoted
    return raw, names, params


class ZitadelHttpSignatureChecker:
    binds_key = True

    def __init__(
        self,
        keys: Sequence[ZitadelPublicKey],
        *,
        clock: ZitadelClock = system_clock,
        max_age_seconds: float = 60,
        replay: ZitadelReplayGuard | bool | None = None,
    ) -> None:
        """``replay=False`` turns the replay guard off. The default is a guard in memory."""
        if not keys:
            raise config_invalid("keys")
        self._keys = tuple(keys)
        self._clock = clock
        self._max_age = max_age_seconds
        self._replay: ZitadelReplayGuard | None
        if isinstance(replay, ZitadelReplayGuard):
            self._replay = replay
        elif replay is False:
            self._replay = None
        else:
            self._replay = ZitadelReplayGuard(ZitadelMemoryCache(clock=clock))

    def check(self, request: Request, claims: Mapping[str, Any]) -> Headers:
        found_input = _parse_input(request.headers.get("signature-input"))
        if found_input is None:
            raise _invalid()
        raw, names, params = found_input
        # The parts of a form are read by others than this check, so they cannot be verified.
        media = (request.headers.get("content-type") or "").strip().lower()
        if media.startswith("multipart/") or len(request.body) > _MAX_BODY:
            raise _invalid()
        data = request.body
        required = ["@method", "@authority", "@path", "@query"]
        if "authorization" in request.headers:
            required.append("authorization")
        # An empty body counts too, so that nobody can take a signed body away.
        if (
            data
            or request.method in _WITH_BODY
            or "content-digest" in names
            or "content-digest" in request.headers
        ):
            required.append("content-digest")
            if request.headers.get("content-digest") != _digest(data):
                raise _invalid()
        if not all(name in names for name in required):
            raise _invalid()
        now = self._clock.now()
        created = params.get("created", "")
        if not re.fullmatch(r"[0-9]{1,18}", created) or not (
            abs(now - float(created)) <= self._max_age
        ):
            raise _invalid()
        # The signer can end its signature earlier (RFC 9421 section 2.3).
        expires = params.get("expires")
        if expires is not None and not (
            re.fullmatch(r"[0-9]{1,15}", expires) and now <= int(expires)
        ):
            raise _invalid()
        found = re.fullmatch(r"sig1=:([A-Za-z0-9+/=]+):?", request.headers.get("signature") or "")
        signed = _base(request, names, raw)
        if found is None or signed is None:
            raise _invalid()
        try:
            text = found[1]
            signature = base64.b64decode(text + "=" * (-len(text) % 4), validate=True)
        except (binascii.Error, ValueError) as cause:
            raise _invalid() from cause
        key_id = params.get("keyid")
        for key in self._keys:
            if key_id and key.key_id != key_id:
                continue
            algorithm = next((a for a in STANDARD_ALGORITHMS if a.name == key.algorithm), None)
            if algorithm is None or not algorithm.verify(key, signed, signature):
                continue
            # A bound token counts only with the key that it names.
            if "cnf" in claims:
                bound = claims["cnf"]
                if not isinstance(bound, dict) or bound.get("jkt") != ZitadelThumbprint.of(key):
                    continue
            # The signed data, not the signature: ECDSA has a second valid form.
            # One second more than the window, so that its last moment counts too.
            if self._replay is not None and not self._replay.first(
                "signature", signed.decode("utf-8", "replace"), 2 * self._max_age + 1
            ):
                raise ZitadelAuthError("proof_repeated", standard=_STANDARD)
            return Headers()
        raise _invalid()
