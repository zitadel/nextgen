"""The grants, the token endpoint and its relatives, and the renewal of a token set."""

from __future__ import annotations

import contextlib
import hashlib
import threading
import uuid
from collections.abc import Callable, Mapping, Sequence
from dataclasses import dataclass, replace
from datetime import UTC, datetime
from typing import Any, Protocol
from urllib.parse import urlencode

from zitadel_auth.credential.credential import ZitadelCredential, ZitadelTokenRequest
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import (
    ZitadelAccessToken,
    ZitadelIdToken,
    ZitadelRefreshToken,
)
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.internal.text import b64url, parse_json, to_json
from zitadel_auth.jose.jose import ZitadelJwt, ZitadelSigner
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.port.port import ZitadelClock, ZitadelServices, system_clock
from zitadel_auth.port.transport import Headers, Request, fetch
from zitadel_auth.proof.dpop import ZitadelDPoPSender
from zitadel_auth.telemetry.telemetry import ZitadelAttributes, observe, server

Pairs = list[tuple[str, str]]


class ZitadelGrant(Protocol):
    def parameters(self) -> Pairs: ...


def _params(
    values: Mapping[str, str | None], scopes: Sequence[Any] = (), resources: Sequence[str] = ()
) -> Pairs:
    out = [(name, value) for name, value in values.items() if value is not None]
    if scopes:
        out.append(("scope", " ".join(dict.fromkeys(str(s) for s in scopes))))
    out += [("resource", str(r)) for r in resources]
    return out


class ZitadelCodeGrant:
    def __init__(
        self, *, code: str, verifier: str, redirect_url: str, resources: Sequence[str] = ()
    ) -> None:
        self._values = {
            "grant_type": "authorization_code",
            "code": code,
            "code_verifier": verifier,
            "redirect_uri": redirect_url,
        }
        self._resources = tuple(resources)

    def parameters(self) -> Pairs:
        return _params(self._values, (), self._resources)


class ZitadelRefreshGrant:
    def __init__(
        self,
        token: ZitadelRefreshToken | None,
        *,
        scopes: Sequence[ZitadelScope] = (),
        resources: Sequence[str] = (),
    ) -> None:
        self._token = token
        self._scopes = tuple(scopes)
        self._resources = tuple(resources)

    def parameters(self) -> Pairs:
        if self._token is None:
            raise ZitadelAuthError("login_required")
        values = {"grant_type": "refresh_token", "refresh_token": self._token.reveal()}
        return _params(values, self._scopes, self._resources)


class ZitadelServiceGrant:
    def __init__(
        self, *, scopes: Sequence[ZitadelScope] = (), resources: Sequence[str] = ()
    ) -> None:
        self._scopes = tuple(scopes)
        self._resources = tuple(resources)

    def parameters(self) -> Pairs:
        return _params({"grant_type": "client_credentials"}, self._scopes, self._resources)


class ZitadelAssertionGrant:
    """The JWT bearer grant of RFC 7523, for a service user with a key."""

    def __init__(
        self,
        *,
        signer: ZitadelSigner,
        subject: str,
        audience: str,
        scopes: Sequence[ZitadelScope] = (),
        resources: Sequence[str] = (),
        clock: ZitadelClock = system_clock,
    ) -> None:
        self._signer = signer
        self._subject = subject
        self._audience = audience
        self._scopes = tuple(scopes)
        self._clock = clock

    def parameters(self) -> Pairs:
        if self._signer is None or not self._subject:
            raise config_invalid("assertion")
        now = int(self._clock.now())
        claims = {
            "iss": str(self._subject),
            "sub": str(self._subject),
            "aud": str(self._audience),
            "iat": now,
            "exp": now + 60,
            "jti": str(uuid.uuid4()),
        }
        assertion = ZitadelJwt().sign(claims, self._signer)
        values = {
            "grant_type": "urn:ietf:params:oauth:grant-type:jwt-bearer",
            "assertion": assertion,
        }
        return _params(values, self._scopes)


@dataclass(frozen=True, kw_only=True)
class ZitadelTokenSet:
    """``expires_at`` is unix time in seconds."""

    access_token: ZitadelAccessToken
    expires_at: float | None = None
    refresh_token: ZitadelRefreshToken | None = None
    id_token: ZitadelIdToken | None = None
    scopes: tuple[ZitadelScope, ...] = ()


def to_wire_tokens(tokens: ZitadelTokenSet) -> dict[str, Any]:
    wire: dict[str, Any] = {"access_token": tokens.access_token.reveal()}
    if tokens.expires_at is not None:
        wire["expires_at"] = int(tokens.expires_at // 1)
    if tokens.refresh_token is not None:
        wire["refresh_token"] = tokens.refresh_token.reveal()
    if tokens.id_token is not None:
        wire["id_token"] = tokens.id_token.reveal()
    if tokens.scopes:
        wire["scopes"] = [s.value for s in tokens.scopes]
    return wire


def from_wire_tokens(wire: Mapping[str, Any]) -> ZitadelTokenSet:
    refresh, identity = wire.get("refresh_token"), wire.get("id_token")
    return ZitadelTokenSet(
        access_token=ZitadelAccessToken(wire.get("access_token") or ""),
        expires_at=wire.get("expires_at") or None,
        refresh_token=ZitadelRefreshToken(refresh) if refresh else None,
        id_token=ZitadelIdToken(identity) if identity else None,
        scopes=tuple(ZitadelScope.from_string(s) for s in wire.get("scopes") or ()),
    )


class ZitadelTokenClient:
    """Calls the token, introspection and revocation endpoints with the client credential."""

    def __init__(
        self,
        *,
        metadata: Callable[[], ZitadelServerMetadata],
        credential: ZitadelCredential,
        services: ZitadelServices,
        client_id: str | None = None,
    ) -> None:
        self._metadata = metadata
        self._credential = credential
        self.services = services
        self._client_id = client_id
        self._dpop: ZitadelDPoPSender | None = None
        # The last DPoP-Nonce of each endpoint.
        self._nonces: dict[str, str] = {}

    def with_credential(self, credential: ZitadelCredential) -> ZitadelTokenClient:
        other = ZitadelTokenClient(
            metadata=self._metadata,
            credential=credential,
            services=self.services,
            client_id=self._client_id,
        )
        other._dpop = self._dpop
        other._nonces = self._nonces
        return other

    def with_dpop(self, sender: ZitadelDPoPSender) -> ZitadelTokenClient:
        other = self.with_credential(self._credential)
        other._dpop = sender
        other._nonces = {}
        return other

    def request(self, grant: ZitadelGrant) -> ZitadelTokenSet:
        with observe(ZitadelAttributes.SPAN_TOKEN_REQUEST) as attributes:
            try:
                return self._request(grant, attributes)
            except ZitadelAuthError as error:
                if error.server_error is not None:
                    attributes[ZitadelAttributes.SERVER_ERROR] = error.server_error
                raise

    def _request(self, grant: ZitadelGrant, attributes: dict[str, Any]) -> ZitadelTokenSet:
        metadata = self._metadata()
        started = self.services.clock.now()
        parameters = grant.parameters()
        attributes[ZitadelAttributes.GRANT_TYPE] = dict(parameters).get("grant_type")
        attributes.update(server(metadata.issuer))
        body = self._token(metadata, grant, parameters)
        access = body.get("access_token")
        kind = str(body.get("token_type")).lower()
        wanted = "bearer" if self._dpop is None else "dpop"
        if not isinstance(access, str) or not access or kind != wanted:
            # A bearer token is never used in the place of a bound one.
            if self._dpop is not None:
                raise ZitadelAuthError("proof_invalid", standard="RFC 9449")
            raise ZitadelAuthError("token_invalid")
        expires = body.get("expires_in")
        try:
            seconds = None if expires is None else float(expires)
        except (ValueError, TypeError, OverflowError):
            seconds = None
        if seconds is not None and not -1e15 < seconds < 1e15:
            seconds = None
        refresh, identity, scope = (body.get(k) for k in ("refresh_token", "id_token", "scope"))
        return ZitadelTokenSet(
            access_token=ZitadelAccessToken(access),
            expires_at=None if seconds is None else started + seconds,
            refresh_token=ZitadelRefreshToken(refresh)
            if isinstance(refresh, str) and refresh
            else None,
            id_token=ZitadelIdToken(identity) if isinstance(identity, str) and identity else None,
            scopes=tuple(ZitadelScope.from_string(s) for s in scope.split(" ") if s)
            if isinstance(scope, str)
            else (),
        )

    def _token(
        self, metadata: ZitadelServerMetadata, grant: ZitadelGrant, parameters: Pairs
    ) -> dict[str, Any]:
        dpop = self._dpop
        # A server without DPoP would give a bearer token.
        if dpop is not None and dpop.algorithm() not in (
            metadata.dpop_signing_alg_values_supported or ()
        ):
            raise ZitadelAuthError("server_refused", standard="RFC 9449")
        return self._send(metadata.token_endpoint, parameters, again=grant.parameters)

    def introspect(self, token: ZitadelAccessToken) -> dict[str, Any]:
        endpoint = self._metadata().introspection_endpoint
        if endpoint is None:
            raise ZitadelAuthError("server_refused")
        return self._send(endpoint, _params({"token": token.reveal()}))

    def revoke(self, token: ZitadelRefreshToken | ZitadelAccessToken) -> None:
        endpoint = self._metadata().revocation_endpoint
        if endpoint is None:
            raise ZitadelAuthError("server_refused")
        hint = "refresh_token" if isinstance(token, ZitadelRefreshToken) else "access_token"
        values = {"token": token.reveal(), "token_type_hint": hint}
        self._send(endpoint, _params(values), empty=True)

    def _send(
        self,
        url: str,
        body: Pairs,
        *,
        empty: bool = False,
        again: Callable[[], Pairs] | None = None,
    ) -> dict[str, Any]:
        """With DPoP, a server that asks for its nonce gets the request once more."""
        before = self._nonces.get(url)
        try:
            return self._attempt(url, body, empty)
        except ZitadelAuthError as error:
            if error.server_error != "use_dpop_nonce" or self._nonces.get(url) == before:
                raise
            return self._attempt(url, body if again is None else again(), empty)

    def _attempt(self, url: str, body: Pairs, empty: bool) -> dict[str, Any]:
        dpop = self._dpop
        request = self._credential.authenticate(
            ZitadelTokenRequest(
                url=url,
                headers={
                    "accept": "application/json",
                    "content-type": "application/x-www-form-urlencoded",
                },
                body=body,
                issuer=self._metadata().issuer,
                client_id=self._client_id,
            )
        )
        headers = Headers(request.headers)
        if dpop is not None:
            proven = dpop.prove(Request(request.url, "POST"), None, self._nonces.get(url))
            headers.set("dpop", proven.headers["dpop"])
        try:
            answer = fetch(
                self.services.transport,
                Request(request.url, "POST", headers, urlencode(request.pairs()).encode()),
                self.services.timeout,
            )
        except OSError as cause:
            raise ZitadelAuthError("server_unavailable", cause=cause) from cause
        nonce = answer.headers.get("dpop-nonce") if dpop is not None else None
        if nonce:
            self._nonces[url] = nonce
        try:
            parsed = parse_json(answer.body)
        except ValueError:
            parsed = None
        if not isinstance(parsed, dict):
            parsed = None
        if answer.ok and (parsed is not None or empty):
            return parsed or {}
        error = (parsed or {}).get("error")
        description = (parsed or {}).get("error_description")
        link = (parsed or {}).get("consent_url")
        reason = (parsed or {}).get("cause")
        consent = error == "consent_required"
        down = answer.status >= 500 or answer.status == 429 or answer.ok
        raise ZitadelAuthError(
            "server_unavailable" if down else "server_refused",
            server_error=error if isinstance(error, str) else None,
            server_description=description if isinstance(description, str) else None,
            consent_url=link if consent and isinstance(link, str) else None,
            consent_cause=reason if consent and isinstance(reason, str) else None,
        )


class ZitadelRevocation:
    def __init__(self, client: ZitadelTokenClient) -> None:
        self._client = client

    def revoke(self, token: ZitadelRefreshToken | ZitadelAccessToken) -> None:
        self._client.revoke(token)


_NO_TIME = "0001-01-01T00:00:00Z"


def format_time(value: float) -> str:
    text = datetime.fromtimestamp(value, UTC).isoformat(timespec="milliseconds")
    return text.replace("+00:00", "Z")


def parse_time(value: str) -> float:
    text = value.replace("Z", "+00:00")
    return datetime.fromisoformat(text).timestamp()


class ZitadelTokenRenewer:
    """Renews a token set once, also when many threads or servers ask at the same time."""

    def __init__(
        self, client: ZitadelTokenClient, sealer: ZitadelSealer, services: ZitadelServices
    ) -> None:
        self._client = client
        self._sealer = sealer
        self._services = services
        self._guard = threading.Lock()

    def renew(self, tokens: ZitadelTokenSet, *, resource: str | None = None) -> ZitadelTokenSet:
        refresh = tokens.refresh_token
        if refresh is None:
            raise ZitadelAuthError("renewal_refused")
        with observe(ZitadelAttributes.SPAN_SESSION_RENEW) as attributes:
            try:
                renewed = self._renew(self._key(refresh), tokens, refresh, resource)
                attributes[ZitadelAttributes.RENEWAL_RESULT] = "renewed"
                return renewed
            except Exception as error:
                attributes[ZitadelAttributes.RENEWAL_RESULT] = (
                    "refused"
                    if ZitadelAuthError.has_code(error, "renewal_refused")
                    else "temporary_failure"
                )
                raise

    @staticmethod
    def _key(token: ZitadelRefreshToken) -> str:
        return f"zitadel:renewal:{b64url(hashlib.sha256(token.reveal().encode()).digest())}"

    def _renew(
        self,
        key: str,
        old: ZitadelTokenSet,
        refresh: ZitadelRefreshToken,
        resource: str | None,
    ) -> ZitadelTokenSet:
        seconds = -(-self._services.timeout // 1)
        slot = resource or ""
        with self._services.locker.lock(key, lease_seconds=seconds * 2, wait_seconds=seconds * 2):
            cached = self._cached(key)
            if cached and slot in cached:
                return cached[slot]
            # Another resource has used the token already, so its successor is next.
            latest = list(cached.values())[-1].refresh_token if cached else None
            current = latest or refresh
            try:
                renewed = self._client.request(
                    ZitadelRefreshGrant(current, resources=() if resource is None else (resource,))
                )
            except ZitadelAuthError as error:
                if error.code == "server_refused" and error.server_error in (
                    "invalid_grant",
                    "invalid_request",
                ):
                    # Another server can have used the token at the same moment.
                    other = (self._cached(key) or {}).get(slot)
                    if other is not None:
                        return other
                    raise ZitadelAuthError("renewal_refused", cause=error) from error
                raise
            full = replace(
                renewed,
                refresh_token=renewed.refresh_token or current,
                id_token=renewed.id_token or old.id_token,
                scopes=renewed.scopes or old.scopes,
            )
            # The refresh token is spent, so a failing cache must not lose the new one.
            sets = {**(cached or {}), slot: full}
            assert full.refresh_token is not None
            keys = [key]
            if current != refresh:
                # Also under the token that was spent now, for a session that holds it.
                keys.append(self._key(current))
            for one in keys:
                with contextlib.suppress(Exception):
                    self._remember(one, sets, full.refresh_token)
            return full

    def _remember(
        self, key: str, sets: Mapping[str, ZitadelTokenSet], latest: ZitadelRefreshToken
    ) -> None:
        renewal = {
            "RefreshToken": latest.reveal(),
            "Sets": {
                slot: {
                    "AccessToken": one.access_token.reveal(),
                    "ExpiresAt": _NO_TIME
                    if one.expires_at is None
                    else format_time(one.expires_at),
                    "IDToken": "" if one.id_token is None else one.id_token.reveal(),
                    "Scopes": [s.value for s in one.scopes] or None,
                }
                for slot, one in sets.items()
            },
        }
        self._services.cache.put(key, self._sealer.seal("renewal", to_json(renewal)), 60)

    def _cached(self, key: str) -> dict[str, ZitadelTokenSet] | None:
        try:
            sealed = self._services.cache.get(key)
        except Exception:
            sealed = None
        plain = None if sealed is None else self._sealer.open("renewal", sealed)
        if plain is None:
            return None
        renewal = parse_json(plain)
        return {
            slot: from_wire_tokens(
                {
                    "access_token": one["AccessToken"],
                    "expires_at": None
                    if one["ExpiresAt"].startswith("0001-")
                    else int(parse_time(one["ExpiresAt"]) // 1),
                    "refresh_token": renewal["RefreshToken"],
                    "id_token": one.get("IDToken"),
                    "scopes": one.get("Scopes"),
                }
            )
            for slot, one in (renewal.get("Sets") or {}).items()
        }


__all__ = [
    "ZitadelAssertionGrant",
    "ZitadelCodeGrant",
    "ZitadelGrant",
    "ZitadelRefreshGrant",
    "ZitadelRevocation",
    "ZitadelServiceGrant",
    "ZitadelTokenClient",
    "ZitadelTokenRenewer",
    "ZitadelTokenSet",
    "b64url",
    "from_wire_tokens",
    "to_wire_tokens",
]
