"""Local (JWT) and remote (introspection) verification of access tokens."""

from __future__ import annotations

import contextlib
import hashlib
import json
from collections.abc import Callable, Iterable
from typing import Any

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import (
    ZitadelDialect,
    ZitadelExpectation,
    ZitadelPrincipal,
    ZitadelTokenVerifier,
    ZitadelV5Dialect,
    check_expectation,
)
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelTokenClient
from zitadel_auth.internal.text import b64url, from_b64url, parse_json, to_json
from zitadel_auth.jose.jose import ZitadelAlgorithm, ZitadelJwt
from zitadel_auth.jose.keyset import ZitadelKeySet
from zitadel_auth.port.port import ZitadelClock, system_clock
from zitadel_auth.telemetry.telemetry import ZitadelAttributes, observe, server

_ID_ONLY = ("nonce", "at_hash", "sid", "azp", "events")


def _type_name(value: Any) -> str:
    return str("" if value is None else value).lower().removeprefix("application/")


def _require_access_token(token: str, want: str | None) -> None:
    claims = ZitadelJwt.peek(token)
    try:
        header = json.loads(from_b64url(token.split(".")[0]).decode("utf-8", "replace"))
        assert isinstance(header, dict)
    except (ValueError, AssertionError, RecursionError):
        raise ZitadelAuthError("token_invalid") from None

    kind = _type_name(header.get("typ"))
    if want is None:
        access = kind == "at+jwt" or (
            kind in ("jwt", "")
            and not any(one in claims for one in _ID_ONLY)
            and isinstance(claims.get("jti"), str)
        )
    else:
        access = kind == _type_name(want)
    if not access:
        raise ZitadelAuthError("token_invalid")


class ZitadelLocalVerifier:
    """Checks a signed token with the keys of the issuer."""

    def __init__(
        self,
        *,
        keys: Callable[[], ZitadelKeySet],
        dialect: ZitadelDialect,
        clock: ZitadelClock = system_clock,
        leeway_seconds: float = 60,
        algorithms: Iterable[ZitadelAlgorithm] | None = None,
    ) -> None:
        self._jwt = ZitadelJwt(clock=clock, leeway_seconds=leeway_seconds, algorithms=algorithms)
        self._keys = keys
        self._dialect = dialect

    def verify(self, token: ZitadelAccessToken, want: ZitadelExpectation) -> ZitadelPrincipal:
        check_expectation(want)
        keys = self._keys()
        _require_access_token(token.reveal(), want.token_type)
        with observe(ZitadelAttributes.SPAN_TOKEN_VERIFY, server(want.issuer)) as attributes:
            claims = self._jwt.verify(
                token.reveal(), keys.keys, issuer=want.issuer, audiences=want.audiences
            )
            principal = self._dialect.principal(claims, token)
            attributes[ZitadelAttributes.TOKEN_KIND] = principal.kind
            return principal


class ZitadelRemoteVerifier:
    """Asks the issuer about a token (introspection, RFC 7662)."""

    def __init__(
        self,
        client: ZitadelTokenClient,
        *,
        cache_for_seconds: float = 0,
        dialect: ZitadelDialect | None = None,
    ) -> None:
        self._client = client
        self._dialect = dialect or ZitadelV5Dialect()
        self._services = client.services
        self._cache_for = cache_for_seconds

    def verify(self, token: ZitadelAccessToken, want: ZitadelExpectation) -> ZitadelPrincipal:
        check_expectation(want)
        key = f"zitadel:introspection:{b64url(hashlib.sha256(token.reveal().encode()).digest())}"
        claims = self._cached(key)
        fresh = claims is None
        if claims is None:
            with observe(ZitadelAttributes.SPAN_TOKEN_INTROSPECT, server(want.issuer)):
                claims = self._client.introspect(token)
        now = self._services.clock.now()
        invalid = ZitadelAuthError("token_invalid")
        # Some servers call a refresh token active. It is no access token.
        if claims.get("active") is not True or str(claims.get("token_type")).lower() == (
            "refresh_token"
        ):
            raise invalid
        # A resource that expects one type refuses an opaque token that does not name it.
        if want.token_type is not None and (
            not isinstance(claims.get("token_type"), str)
            or _type_name(claims.get("token_type")) != _type_name(want.token_type)
        ):
            raise invalid
        # Without an end, a token would stay good when the server forgets it.
        exp, nbf = claims.get("exp"), claims.get("nbf")
        if not isinstance(exp, (int, float)) or isinstance(exp, bool):
            raise invalid
        if isinstance(nbf, (int, float)) and nbf > now + 60:
            raise invalid
        if exp <= now:
            raise ZitadelAuthError("token_expired")
        if claims.get("iss") != want.issuer:
            raise invalid
        aud = claims.get("aud")
        listed = aud if isinstance(aud, list) else [aud]
        if not any(one in listed for one in want.audiences):
            raise invalid
        life = min(self._cache_for, exp - now)
        if fresh and life >= 1:
            # A cache failure is not an answer.
            with contextlib.suppress(Exception):
                self._services.cache.put(key, to_json(claims), int(life))
        return self._dialect.principal(claims, token)

    def _cached(self, key: str) -> dict[str, Any] | None:
        if self._cache_for <= 0:
            return None
        try:
            value = self._services.cache.get(key)
        except Exception:
            value = None
        return None if value is None else parse_json(value)


class ZitadelTokenFormVerifier:
    """A signed token is checked here, any other one at the issuer."""

    def __init__(self, local: ZitadelTokenVerifier, remote: ZitadelTokenVerifier) -> None:
        self._local = local
        self._remote = remote

    def verify(self, token: ZitadelAccessToken, want: ZitadelExpectation) -> ZitadelPrincipal:
        verifier = self._local if ZitadelJwt.looks_like(token.reveal()) else self._remote
        return verifier.verify(token, want)
