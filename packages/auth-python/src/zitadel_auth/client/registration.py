"""How the MCP client is known to an authorization server."""

from __future__ import annotations

from collections.abc import Callable, Sequence
from dataclasses import dataclass
from typing import Any, Protocol
from urllib.parse import urlsplit

from zitadel_auth.credential.credential import (
    ZitadelCredential,
    ZitadelPublicCredential,
    ZitadelSignedCredential,
)
from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.internal.text import to_json
from zitadel_auth.jose.jose import ZitadelSigner
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.port.web import Headers, Request, Response


@dataclass(frozen=True)
class ZitadelRegisteredClient:
    client_id: str
    credential: ZitadelCredential


class ZitadelRegistration(Protocol):
    def client(self, server: ZitadelServerMetadata) -> ZitadelRegisteredClient | None: ...


class ZitadelFixedRegistration:
    """A client that was made at one issuer."""

    def __init__(
        self, *, issuer: str, client_id: str, credential: ZitadelCredential | None = None
    ) -> None:
        self._issuer = str(issuer)
        self._client = ZitadelRegisteredClient(
            str(client_id), credential or ZitadelPublicCredential(client_id)
        )

    def client(self, server: ZitadelServerMetadata) -> ZitadelRegisteredClient | None:
        return self._client if server.issuer == self._issuer else None


@dataclass(frozen=True, kw_only=True)
class ZitadelClientInfo:
    name: str
    redirect_urls: Sequence[str]
    application_type: str | None = None
    client_url: str | None = None
    logo_url: str | None = None
    grant_types: Sequence[str] | None = None
    response_types: Sequence[str] | None = None


def _local(url: str) -> bool:
    parts = urlsplit(url)
    return parts.scheme not in ("http", "https") or parts.hostname in (
        "localhost",
        "127.0.0.1",
        "::1",
    )


class ZitadelClientDocument:
    """A client ID that is the https address of a metadata document."""

    def __init__(
        self,
        *,
        url: str,
        info: ZitadelClientInfo,
        signer: ZitadelSigner | None = None,
        cache_for_seconds: int = 3600,
    ) -> None:
        parts = urlsplit(url)
        if (
            parts.scheme != "https"
            or parts.path in ("", "/")
            or {".", ".."} & set(parts.path.split("/"))
            or "#" in url
            or parts.username
            or parts.password
            or not info.name
            or not info.redirect_urls
            or cache_for_seconds < 0
        ):
            raise config_invalid("clientDocument")
        self._url = url
        self._signer = signer
        self._cache_for_seconds = cache_for_seconds
        native = all(map(_local, info.redirect_urls))
        fields: dict[str, Any] = {
            "client_id": url,
            "client_name": info.name,
            "redirect_uris": list(info.redirect_urls),
            "application_type": info.application_type or ("native" if native else "web"),
        }
        if info.client_url:
            fields["client_uri"] = info.client_url
        if info.logo_url:
            fields["logo_uri"] = info.logo_url
        fields["grant_types"] = list(info.grant_types or ("authorization_code", "refresh_token"))
        fields["response_types"] = list(info.response_types or ("code",))
        key = None if signer is None else signer.public_key()
        fields["token_endpoint_auth_method"] = "private_key_jwt" if key else "none"
        if key:
            jwk = {**key.jwk, "alg": key.algorithm, "use": "sig"}
            if key.key_id:
                jwk["kid"] = key.key_id
            fields["jwks"] = {"keys": [jwk]}
        self._fields = fields

    def to_dict(self) -> dict[str, Any]:
        return dict(self._fields)

    def handler(self) -> Callable[[Request], Response]:
        body = to_json(self._fields).encode()
        path = urlsplit(self._url).path

        def answer(request: Request) -> Response:
            if request.path != path:
                return Response(404)
            if request.method not in ("GET", "HEAD"):
                return Response(405, Headers({"allow": "GET, HEAD"}))
            headers = Headers(
                {
                    "content-type": "application/json",
                    "cache-control": f"public, max-age={self._cache_for_seconds}",
                }
            )
            return Response(200, headers, b"" if request.method == "HEAD" else body)

        return answer

    def client(self, server: ZitadelServerMetadata) -> ZitadelRegisteredClient | None:
        if not server.client_id_metadata_document_supported:
            return None
        credential: ZitadelCredential = (
            ZitadelSignedCredential(self._signer, client_id=self._url)
            if self._signer
            else ZitadelPublicCredential(self._url)
        )
        return ZitadelRegisteredClient(self._url, credential)
