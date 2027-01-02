"""Tokens of services, and tokens of a session for other APIs."""

from __future__ import annotations

import contextlib
import hashlib
import secrets
import threading
from collections.abc import Callable, Sequence
from dataclasses import replace
from typing import TYPE_CHECKING, Any, Protocol

from zitadel_auth.credential.credential import ZitadelCredential
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelRefreshToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.grant.grant import (
    ZitadelAssertionGrant,
    ZitadelGrant,
    ZitadelServiceGrant,
    ZitadelTokenClient,
    ZitadelTokenRenewer,
    format_time,
    parse_time,
)
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.internal.text import b64url, from_b64url, parse_json, to_json
from zitadel_auth.jose.jose import ZitadelSigner, ZitadelThumbprint
from zitadel_auth.port.port import ZitadelServices
from zitadel_auth.proof.signature import ZitadelProofSender

if TYPE_CHECKING:
    from zitadel_auth.session.session import ZitadelUserSession


class ZitadelTokenSource(Protocol):
    @property
    def proof(self) -> ZitadelProofSender | None: ...

    def token(self) -> ZitadelAccessToken: ...


class _Revocations:
    """The revoked tokens and the cache keys of the sources of one ``ZitadelTokens``."""

    def __init__(self) -> None:
        self._tokens: dict[bytes, None] = {}
        self._lock = threading.Lock()
        self.keys: set[str] = set()

    def revoke(self, token: str) -> None:
        """Remember the digest of the token, for the last 10,000 of them."""
        with self._lock:
            self._tokens[hashlib.sha256(token.encode()).digest()] = None
            if len(self._tokens) > 10_000:
                del self._tokens[next(iter(self._tokens))]

    def has(self, token: str) -> bool:
        return hashlib.sha256(token.encode()).digest() in self._tokens


def _forget(services: ZitadelServices, sealer: ZitadelSealer, key: str, token: str) -> None:
    """Replace the cache entry with one that reads as absent, if it holds the token."""
    with contextlib.suppress(Exception):
        sealed = services.cache.get(key)
        plain = sealer.open("service-token", sealed) if sealed else None
        if plain is not None and parse_json(plain)["Token"] == token:
            services.cache.put(key, "", 1)


class ZitadelServiceTokenSource:
    """A token of the application itself, cached until shortly before it expires."""

    def __init__(
        self,
        *,
        client: ZitadelTokenClient,
        services: ZitadelServices,
        sealer: ZitadelSealer | None = None,
        scopes: Sequence[ZitadelScope] = (),
        resources: Sequence[str] = (),
        grant: ZitadelGrant | None = None,
        id: str | Callable[[], str] | None = None,
        proof: ZitadelProofSender | None = None,
    ) -> None:
        self.proof = proof
        self._client = client
        self._services = services
        self._sealer = sealer
        self._grant = grant or ZitadelServiceGrant(scopes=scopes, resources=resources)
        self._id = id
        self._scopes = tuple(scopes)
        self._resources = tuple(resources)
        # Another grant without a name of its own can be another client.
        self._shared = grant is None or id is not None
        self._held: tuple[ZitadelAccessToken, float] | None = None
        self._revocations = _Revocations()
        self._lock = threading.Lock()

    def _identity(self) -> str:
        name = self._id() if callable(self._id) else (self._id or "")
        # A bound token works with one key only, so keys never share a token.
        thumbprint = getattr(self.proof, "thumbprint", None)
        if thumbprint is not None:
            name += f"\0dpop:{thumbprint()}"
        return "\0".join(
            [name, " ".join(map(str, self._resources)), " ".join(map(str, self._scopes))]
        )

    def token(self) -> ZitadelAccessToken:
        # A caller that waits for the fetch of another gives up after the timeout of the
        # services. The fetch goes on for the caller that holds the lock.
        if not self._lock.acquire(timeout=self._services.timeout):
            raise ZitadelAuthError("try_again")
        try:
            if (
                self._held is not None
                and self._held[1] > self._services.clock.now()
                and not self._revocations.has(self._held[0].reveal())
            ):
                return self._held[0]
            return self._fetch()
        finally:
            self._lock.release()

    def _fetch(self) -> ZitadelAccessToken:
        digest = hashlib.sha256(self._identity().encode()).digest()
        key = f"zitadel:token:{b64url(digest)}"
        now = self._services.clock.now()
        sealer = self._sealer if self._shared else None
        if sealer is not None:
            self._revocations.keys.add(key)
        sealed = sealer and self._services.cache.get(key)
        plain = sealer.open("service-token", sealed) if sealer and sealed else None
        if plain is not None:
            cached = parse_json(plain)
            until = parse_time(cached["Expires"]) - 30
            if until > now and not self._revocations.has(cached["Token"]):
                self._held = (ZitadelAccessToken(cached["Token"]), until)
                return self._held[0]
        tokens = self._client.request(self._grant)
        until = (tokens.expires_at if tokens.expires_at is not None else now + 60) - 30
        self._held = (tokens.access_token, until)
        life = int(until - now)
        if sealer is not None and tokens.expires_at is not None and life > 0:
            value = {
                "Token": tokens.access_token.reveal(),
                "Expires": format_time(tokens.expires_at),
            }
            self._services.cache.put(key, sealer.seal("service-token", to_json(value)), life)
            if self._revocations.has(value["Token"]):
                _forget(self._services, sealer, key, value["Token"])
        return tokens.access_token


class _SessionTokenSource:
    def __init__(self, session: ZitadelUserSession, proof: ZitadelProofSender | None) -> None:
        self._session = session
        self.proof = proof

    def token(self) -> ZitadelAccessToken:
        return self._session.access_token()


class ZitadelResourceTokenError(ZitadelAuthError):
    """The new token does not name the resource. ``session`` holds the rotated refresh token."""

    def __init__(self, session: ZitadelUserSession) -> None:
        super().__init__("token_invalid")
        self.session = session


def _names(token: str, audience: str) -> bool:
    """Whether the token names the audience. An opaque token cannot be read here."""
    parts = token.split(".")
    if len(parts) < 3:
        return True
    try:
        text = parts[1].replace("+", "-").replace("/", "_").rstrip("=")
        claims = parse_json(from_b64url(text).decode("utf-8", "replace"))
        aud = claims.get("aud")
    except (ValueError, AttributeError):
        return True
    return audience in (aud if isinstance(aud, list) else [aud])


class ZitadelTokens:
    def __init__(
        self,
        *,
        client: ZitadelTokenClient,
        services: ZitadelServices,
        client_id: str,
        sealer: ZitadelSealer | None = None,
        renewer: ZitadelTokenRenewer | None = None,
        replaces_access_token: bool = False,
        issuer: str | None = None,
        proof: ZitadelProofSender | None = None,
        login_url: Callable[[str], str | None] | None = None,
        project_scopes: Callable[[Sequence[str]], Sequence[ZitadelScope]] | None = None,
    ) -> None:
        self._client = client
        self._services = services
        self._sealer = sealer
        self._client_id = client_id
        self._renewer = renewer or ZitadelTokenRenewer(
            client,
            sealer or ZitadelSealer([ZitadelSecret(b64url(secrets.token_bytes(32)))]),
            services,
        )
        self._replaces = replaces_access_token
        self._issuer = issuer
        self._proof = proof
        self._login_url = login_url
        self._project_scopes = project_scopes
        self._sources: dict[str, ZitadelServiceTokenSource] = {}
        self._revocations = _Revocations()
        self._lock = threading.Lock()

    def service(
        self,
        *,
        scopes: Sequence[ZitadelScope] = (),
        resource: str | None = None,
        projects: Sequence[str] = (),
        credential: ZitadelCredential | None = None,
    ) -> ZitadelTokenSource:
        wanted = self._wanted(scopes, resource, projects)
        if credential is not None:
            own = ZitadelServiceTokenSource(
                **wanted,
                client=self._client.with_credential(credential),
                services=self._services,
                proof=self._proof,
            )
            own._revocations = self._revocations
            return own
        return self._source(
            _cache_key(wanted), id="\n".join([self._issuer or "", self._client_id]), **wanted
        )

    def assertion(
        self,
        subject: str,
        signer: ZitadelSigner,
        *,
        scopes: Sequence[ZitadelScope] = (),
        resource: str | None = None,
        projects: Sequence[str] = (),
    ) -> ZitadelTokenSource:
        if not subject or signer is None or self._issuer is None:
            raise config_invalid("assertion")
        wanted = self._wanted(scopes, resource, projects)
        grant = ZitadelAssertionGrant(
            signer=signer,
            subject=subject,
            audience=self._issuer,
            clock=self._services.clock,
            **wanted,
        )

        def identity() -> str:
            return _assertion_key(signer, subject, self._issuer or "", self._client_id)

        key = f"{identity()}|{_cache_key(wanted)}"
        return self._source(key, grant=grant, id=identity, **wanted)

    def _wanted(
        self, scopes: Sequence[ZitadelScope], resource: str | None, projects: Sequence[str]
    ) -> dict[str, Any]:
        own = self._project_scopes(projects) if projects and self._project_scopes else ()
        return {
            "scopes": (*scopes, *own),
            "resources": () if resource is None else (resource,),
        }

    def _source(self, key: str, **options: Any) -> ZitadelServiceTokenSource:
        with self._lock:
            source = self._sources.get(key)
            if source is None:
                # The oldest source goes first, so the keys of one caller cannot grow without limit.
                while len(self._sources) >= _MAX_SOURCES:
                    del self._sources[next(iter(self._sources))]
                source = ZitadelServiceTokenSource(
                    client=self._client,
                    services=self._services,
                    sealer=self._sealer,
                    proof=self._proof,
                    **options,
                )
                source._revocations = self._revocations
                self._sources[key] = source
            return source

    def access_token_for(self, session: ZitadelUserSession, resource: str) -> ZitadelUserSession:
        """The session with a token for one of the APIs that the login asked for."""
        held = session.resource_tokens.get(resource)
        if held is None and resource not in session.requested_resources:
            raise config_invalid("resource")
        soon = self._services.clock.now() + 30
        if held is not None and (held.expires_at is None or held.expires_at > soon):
            return session
        refresh = session.tokens.refresh_token
        if refresh is None:
            raise ZitadelAuthError("login_required")
        try:
            tokens = self._renewer.renew(session.tokens, resource=resource)
        except ZitadelAuthError as error:
            # Such a server grants each API with a login of its own.
            if (
                not self._replaces
                and error.code == "server_refused"
                and error.server_error == "invalid_target"
            ):
                url = self._login_url(resource) if self._login_url else None
                raise ZitadelAuthError("login_required", login_url=url, cause=error) from error
            raise
        # A rotated refresh token replaces the old one, which no longer works. ZITADEL v4
        # also cancels the old access token, also when the new one is refused below.
        main = replace(session.tokens, refresh_token=tokens.refresh_token or refresh)
        if self._replaces:
            main = replace(main, access_token=tokens.access_token, expires_at=tokens.expires_at)
        updated = session.replace(tokens=main)
        # ZITADEL v4 ignores the resource and names the project instead.
        project = session.requested_resources.get(resource)
        audience = (project or resource) if self._replaces else resource
        if not _names(tokens.access_token.reveal(), str(audience)):
            raise ZitadelResourceTokenError(updated)
        kept = dict(session.resource_tokens)
        kept[resource] = replace(
            tokens,
            refresh_token=None,
            id_token=None,
            scopes=tokens.scopes or (held.scopes if held else ()),
        )
        return updated.replace(resource_tokens=kept)

    def session(self, session: ZitadelUserSession) -> ZitadelTokenSource:
        return _SessionTokenSource(session, self._proof)

    def revoke(self, token: ZitadelRefreshToken | ZitadelAccessToken) -> None:
        """Cancel a token (RFC 7009). No source gives it again, and it leaves the cache."""
        try:
            self._client.revoke(token)
        finally:
            revoked = token.reveal()
            self._revocations.revoke(revoked)
            if self._sealer is not None:
                for key in self._revocations.keys.copy():
                    _forget(self._services, self._sealer, key, revoked)


def _assertion_key(signer: ZitadelSigner, subject: str, issuer: str, client_id: str) -> str:
    key = signer.public_key()
    return "\n".join(
        [f"assertion:{subject}", key.key_id or "", ZitadelThumbprint.of(key), issuer, client_id]
    )


_MAX_SOURCES = 1000


def _cache_key(wanted: dict[str, Any]) -> str:
    return f"{' '.join(map(str, wanted['scopes']))}|{' '.join(map(str, wanted['resources']))}"
