"""Server metadata (OpenID discovery and RFC 8414)."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any
from urllib.parse import urlsplit

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.internal.text import is_secure_url, origin, parse_json, to_json
from zitadel_auth.port.port import ZitadelServices
from zitadel_auth.port.web import Headers, Request, fetch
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
    """Reads the metadata of an issuer and caches it for one hour."""

    def __init__(self, services: ZitadelServices) -> None:
        self._services = services

    def discover(self, issuer: str) -> ZitadelServerMetadata:
        key = f"zitadel:metadata:{issuer}"
        cached = self._services.cache.get(key)
        if cached is not None:
            return parse_server_metadata(parse_json(cached), issuer)
        with observe(ZitadelAttributes.SPAN_METADATA_FETCH, server(issuer)) as attributes:
            return self._fetch(issuer, key, attributes)

    def _fetch(self, issuer: str, key: str, attributes: dict[str, Any]) -> ZitadelServerMetadata:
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
                attributes[ZitadelAttributes.STATUS_CODE] = answer.status
                document = parse_json(answer.body) if answer.ok else None
            except (OSError, ValueError) as cause:
                raise ZitadelAuthError("server_unavailable", cause=cause) from cause
            if document is not None:
                metadata = parse_server_metadata(document, issuer)
                self._services.cache.put(key, to_json(document), 3600)
                return metadata
            down = down or answer.status >= 500
        raise ZitadelAuthError("server_unavailable" if down else "server_refused")
