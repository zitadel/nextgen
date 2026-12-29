"""Server metadata (OpenID discovery and RFC 8414)."""

from __future__ import annotations

import contextlib
from dataclasses import dataclass
from typing import Any
from urllib.parse import urlsplit

from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.internal.text import is_secure_url, origin, parse_json, to_json
from zitadel_auth.port.port import ZitadelServices
from zitadel_auth.port.transport import Headers, Request, fetch
from zitadel_auth.telemetry.telemetry import ZitadelAttributes, observe, server

_FIELDS = {
    "authorization_endpoint": "authorization_endpoint",
    "token_endpoint": "token_endpoint",
    "keys_url": "jwks_uri",
    "introspection_endpoint": "introspection_endpoint",
    "revocation_endpoint": "revocation_endpoint",
    "end_session_endpoint": "end_session_endpoint",
    "userinfo_endpoint": "userinfo_endpoint",
}


_FRESH = 3600
_RETRY = 30
_KEPT = 86400


@dataclass
class _Outcome:
    temporary: bool = False
    invalid: bool = False


def _kept(text: str | None) -> tuple[int, Any] | None:
    """The cached copy, none for a missing or unreadable entry."""
    if text is None:
        return None
    try:
        entry = parse_json(text)
    except ValueError:
        return None
    if not isinstance(entry, dict) or not isinstance(entry.get("until"), int):
        return None
    return entry["until"], entry.get("document")


@dataclass(frozen=True, kw_only=True)
class ZitadelServerMetadata:
    issuer: str
    token_endpoint: str
    authorization_endpoint: str | None = None
    keys_url: str | None = None
    introspection_endpoint: str | None = None
    revocation_endpoint: str | None = None
    end_session_endpoint: str | None = None
    userinfo_endpoint: str | None = None
    authorization_response_iss_parameter_supported: bool = False
    client_id_metadata_document_supported: bool = False
    dpop_signing_alg_values_supported: tuple[str, ...] | None = None


def parse_server_metadata(document: Any, issuer: str) -> ZitadelServerMetadata:
    """The issuer must be equal, and only https (or loopback) endpoints are kept."""
    if not isinstance(document, dict):
        raise ZitadelAuthError("server_refused")
    if document.get("issuer") != issuer:
        named = document.get("issuer")
        # The same issuer written with or without a trailing slash is a configuration error.
        if isinstance(named, str) and named.rstrip("/") == issuer.rstrip("/"):
            raise config_invalid("issuer")
        raise ZitadelAuthError("issuer_mismatch")
    found: dict[str, Any] = {}
    for name, wire in _FIELDS.items():
        value = document.get(wire)
        if isinstance(value, str) and is_secure_url(value):
            found[name] = value
    if "token_endpoint" not in found:
        raise ZitadelAuthError("server_refused")
    algorithms = document.get("dpop_signing_alg_values_supported")
    return ZitadelServerMetadata(
        issuer=str(issuer),
        authorization_response_iss_parameter_supported=document.get(
            "authorization_response_iss_parameter_supported"
        )
        is True,
        client_id_metadata_document_supported=document.get("client_id_metadata_document_supported")
        is True,
        dpop_signing_alg_values_supported=tuple(a for a in algorithms if isinstance(a, str))
        if isinstance(algorithms, list)
        else None,
        **found,
    )


class ZitadelDiscovery:
    """Reads the metadata of an issuer and caches it for one hour.

    While the server fails for a short time, the old copy is used for 24 hours at
    most, and the server is asked again after 30 seconds. An invalid answer is an
    error.
    """

    def __init__(self, services: ZitadelServices) -> None:
        self._services = services

    def discover(self, issuer: str) -> ZitadelServerMetadata:
        key = f"zitadel:metadata:{issuer}"
        stored = None
        with contextlib.suppress(Exception):
            stored = self._services.cache.get(key)
        entry = _kept(stored)
        old = None
        if entry is not None:
            with contextlib.suppress(ZitadelAuthError):
                old = parse_server_metadata(entry[1], issuer)
        if entry is not None and old is not None and entry[0] > self._services.clock.now():
            return old
        gate = f"zitadel:metadata-retry:{issuer}"
        added = True
        if old is not None:
            with contextlib.suppress(Exception):
                added = self._services.cache.add_if_absent(gate, _RETRY)
        if old is not None and not added:
            return old
        outcome = _Outcome()
        try:
            with observe(ZitadelAttributes.SPAN_METADATA_FETCH, server(issuer)) as attributes:
                return self._fetch(issuer, key, attributes, outcome)
        except ZitadelAuthError:
            if old is not None and outcome.temporary:
                return old
            if old is not None and outcome.invalid:
                with contextlib.suppress(Exception):
                    self._services.cache.put(key, "{}", 1)
            raise

    def _fetch(
        self, issuer: str, key: str, attributes: dict[str, Any], outcome: _Outcome
    ) -> ZitadelServerMetadata:
        path = urlsplit(issuer).path.removesuffix("/")
        addresses = (
            f"{issuer.removesuffix('/')}/.well-known/openid-configuration",
            f"{origin(issuer)}/.well-known/oauth-authorization-server{path}",
        )
        # An outage at one address is no refusal because the other one is unknown.
        down = False
        for address in addresses:
            try:
                answer = fetch(
                    self._services.transport,
                    Request(address, headers=Headers({"accept": "application/json"})),
                    self._services.timeout,
                )
            except (OSError, ValueError) as cause:
                outcome.temporary = True
                raise ZitadelAuthError("server_unavailable", cause=cause) from cause
            attributes[ZitadelAttributes.STATUS_CODE] = answer.status
            if answer.ok:
                try:
                    document = parse_json(answer.body)
                    metadata = parse_server_metadata(document, issuer)
                except ValueError as cause:
                    outcome.invalid = True
                    raise ZitadelAuthError("server_unavailable", cause=cause) from cause
                except ZitadelAuthError:
                    outcome.invalid = True
                    raise
                until = int(self._services.clock.now()) + _FRESH
                with contextlib.suppress(Exception):
                    self._services.cache.put(
                        key, to_json({"until": until, "document": document}), _KEPT
                    )
                return metadata
            down = down or answer.status >= 500 or answer.status == 429
        outcome.temporary = down
        outcome.invalid = not down
        raise ZitadelAuthError("server_unavailable" if down else "server_refused")
