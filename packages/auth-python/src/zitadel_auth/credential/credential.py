"""How the application proves itself at the token endpoint."""

from __future__ import annotations

import base64
import uuid
from dataclasses import dataclass, field, replace
from typing import Protocol
from urllib.parse import quote_plus

from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import (
    ZitadelAccessToken,
    ZitadelIdToken,
    ZitadelRefreshToken,
    ZitadelSecret,
)
from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.identifier.identifier import ZitadelClientId
from zitadel_auth.internal.text import origin
from zitadel_auth.jose.jose import ZitadelJwt, ZitadelSigner
from zitadel_auth.port.port import ZitadelClock, system_clock

__all__ = [
    "ZitadelAccessToken",
    "ZitadelCredential",
    "ZitadelIdToken",
    "ZitadelPublicCredential",
    "ZitadelRefreshToken",
    "ZitadelSealer",
    "ZitadelSecret",
    "ZitadelSecretCredential",
    "ZitadelSignedCredential",
    "ZitadelTokenRequest",
]


@dataclass(frozen=True)
class ZitadelTokenRequest:
    """A request to the token or a similar endpoint. ``body`` is a form."""

    url: str
    headers: dict[str, str] = field(default_factory=dict)
    body: dict[str, str] | list[tuple[str, str]] = field(default_factory=dict)
    issuer: str | None = None
    client_id: str | None = None

    def pairs(self) -> list[tuple[str, str]]:
        return list(self.body.items()) if isinstance(self.body, dict) else list(self.body)

    def with_values(self, values: dict[str, str]) -> ZitadelTokenRequest:
        kept = [(k, v) for k, v in self.pairs() if k not in values]
        return replace(self, body=kept + list(values.items()))

    def value(self, name: str) -> str | None:
        return next((v for k, v in self.pairs() if k == name), None)

    def __repr__(self) -> str:
        return "ZitadelTokenRequest([redacted])"


class ZitadelCredential(Protocol):
    def authenticate(self, request: ZitadelTokenRequest) -> ZitadelTokenRequest: ...


class ZitadelPublicCredential:
    """An application without a secret: only the client ID is sent."""

    def __init__(self, client_id: ZitadelClientId | str) -> None:
        self._client_id = client_id

    def authenticate(self, request: ZitadelTokenRequest) -> ZitadelTokenRequest:
        if not self._client_id:
            raise config_invalid("clientId")
        return request.with_values({"client_id": str(self._client_id)})


class ZitadelSecretCredential:
    """A client secret, as Basic authorization (the default) or in the body."""

    def __init__(
        self, client_id: ZitadelClientId | str, secret: ZitadelSecret, placement: str = "header"
    ) -> None:
        self._client_id = client_id
        self._secret = secret
        self._placement = placement

    def authenticate(self, request: ZitadelTokenRequest) -> ZitadelTokenRequest:
        if not self._client_id:
            raise config_invalid("clientId")
        if self._placement == "body":
            return request.with_values(
                {"client_id": str(self._client_id), "client_secret": self._secret.reveal()}
            )
        # RFC 6749 section 2.3.1: both parts are form encoded before the Basic encoding.
        pair = f"{_form(str(self._client_id))}:{_form(self._secret.reveal())}"
        basic = base64.b64encode(pair.encode()).decode()
        return replace(request, headers={**request.headers, "authorization": f"Basic {basic}"})


def _form(text: str) -> str:
    # The form encoding of URLSearchParams, the same in every library.
    return quote_plus(text, safe="*-._").replace("~", "%7E")


class ZitadelSignedCredential:
    """A signed assertion (private_key_jwt), with a key that never leaves the application."""

    def __init__(
        self,
        signer: ZitadelSigner,
        *,
        client_id: ZitadelClientId | str | None = None,
        clock: ZitadelClock = system_clock,
        audience: str | None = None,
    ) -> None:
        self._signer = signer
        self._client_id = client_id
        self._clock = clock
        self._audience = audience

    def authenticate(self, request: ZitadelTokenRequest) -> ZitadelTokenRequest:
        now = int(self._clock.now())
        client_id = str(self._client_id or request.client_id or "")
        if not client_id:
            raise config_invalid("clientId")
        claims = {
            "iss": client_id,
            "sub": client_id,
            "aud": self._audience or request.issuer or origin(request.url),
            "iat": now,
            "exp": now + 60,
            "jti": str(uuid.uuid4()),
        }
        assertion = ZitadelJwt().sign(claims, self._signer, {"typ": "client-authentication+jwt"})
        return request.with_values(
            {
                "client_id": client_id,
                "client_assertion_type": "urn:ietf:params:oauth:client-assertion-type:jwt-bearer",
                "client_assertion": assertion,
            }
        )
