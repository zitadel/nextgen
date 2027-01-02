"""A fake issuer: metadata, keys, tokens, introspection and revocation in memory."""

from __future__ import annotations

import json
import secrets
import uuid
from collections.abc import Callable, Mapping
from dataclasses import dataclass, replace
from typing import Any
from urllib.parse import parse_qs, parse_qsl, urlencode, urlsplit, urlunsplit

from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ec

from zitadel_auth.config.config import ZitadelAuthConfig, ZitadelLifetime
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.internal.text import b64url, is_secure_url
from zitadel_auth.jose.jose import ZitadelJwt, ZitadelPemSigner, ZitadelPublicKey
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.testkit.fakes import TEST_SECRET, ZitadelFakeUser, ZitadelFixedClock


def fake_signer(key_id: str = "key-1") -> ZitadelPemSigner:
    """A new ES256 key, for tests only."""
    key = ec.generate_private_key(ec.SECP256R1())
    pem = key.private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    )
    return ZitadelPemSigner(pem.decode(), algorithm="ES256", key_id=key_id)


def fake_opaque_token() -> ZitadelAccessToken:
    return ZitadelAccessToken(b64url(secrets.token_bytes(24)))


@dataclass(frozen=True)
class ZitadelFakeRequest:
    url: str
    headers: Headers
    body: dict[str, list[str]]


def _json(body: Any, status: int = 200) -> Response:
    headers = Headers({"content-type": "application/json"})
    return Response(status, headers, json.dumps(body).encode())


class ZitadelFakeIssuer:
    """Use the instance as the ``transport`` of the application."""

    client_id = "client-1"

    def __init__(
        self,
        issuer: str = "https://issuer.example.com",
        clock: ZitadelFixedClock | None = None,
    ) -> None:
        self.issuer = issuer
        self.clock = clock or ZitadelFixedClock()
        self.requests: list[ZitadelFakeRequest] = []
        self.claims: dict[str, Any] = {
            "sub": "user-1",
            "auth_time": 1_767_225_600,
            "sid": "server-session-1",
        }
        self.nonce: str | None = None
        self.answers: dict[str, Callable[[], Response]] = {}
        self.revoked: list[str] = []
        self._signer = fake_signer()
        self._codes: dict[str, str] = {}
        self._count = 0
        self._ended = 0

    def config(self, **overrides: Any) -> ZitadelAuthConfig:
        config = ZitadelAuthConfig(
            issuer=self.issuer,
            client_id=self.client_id,
            redirect_url="https://app.example.com/auth/callback",
            secrets=(ZitadelSecret(TEST_SECRET),),
            lifetime=ZitadelLifetime(3600, 86_400),
        )
        return replace(config, **overrides)

    def end_logins(self) -> None:
        """Refuses the refresh tokens that were given out so far."""
        self._ended = self._count

    def public_key(self) -> ZitadelPublicKey:
        return self._signer.public_key()

    def log_in(self, user: ZitadelFakeUser) -> None:
        self.claims = user.claims()

    def token(
        self,
        claims: Mapping[str, Any] | None = None,
        header: Mapping[str, Any] | None = None,
    ) -> str:
        now = int(self.clock.now())
        values = {
            "iss": self.issuer,
            "aud": [self.client_id],
            "iat": now,
            "exp": now + 300,
            **self.claims,
            **(claims or {}),
        }
        values = {k: v for k, v in values.items() if v is not None}
        return ZitadelJwt(clock=self.clock).sign(values, self._signer, header or {"typ": "at+jwt"})

    def service_token(self, client_id: str, audience: str) -> str:
        return self.token(
            {
                "sub": client_id,
                "client_id": client_id,
                "aud": [audience],
                "jti": str(uuid.uuid4()),
                "auth_time": None,
                "sid": None,
            }
        )

    def logout_token(self, user_id: str | None = None, session_id: str | None = None) -> str:
        claims: dict[str, Any] = {
            "sub": user_id,
            "sid": session_id,
            "jti": str(uuid.uuid4()),
            "auth_time": None,
            "events": {"http://schemas.openid.net/event/backchannel-logout": {}},
        }
        kept: dict[str, Any] = self.claims
        self.claims = {}
        try:
            return self.token(claims, {"typ": "logout+jwt"})
        finally:
            self.claims = kept

    def __call__(self, request: Request, timeout: float = 10.0) -> Response:
        url = urlsplit(request.url)
        body = parse_qs(request.body.decode()) if request.method == "POST" else {}
        self.requests.append(ZitadelFakeRequest(request.url, request.headers, body))
        override = self.answers.get(url.path)
        if override is not None:
            return override()

        def first(name: str) -> str:
            return next(iter(body.get(name, [])), "")

        match url.path:
            case "/.well-known/openid-configuration":
                base = self.issuer
                return _json(
                    {
                        "issuer": base,
                        "authorization_endpoint": f"{base}/authorize",
                        "token_endpoint": f"{base}/token",
                        "jwks_uri": f"{base}/keys",
                        "introspection_endpoint": f"{base}/introspect",
                        "revocation_endpoint": f"{base}/revoke",
                        "end_session_endpoint": f"{base}/logout",
                        "code_challenge_methods_supported": ["S256"],
                    }
                )
            case "/authorize":
                query = dict(parse_qsl(url.query))
                target = query.get("redirect_uri", "")
                if not is_secure_url(target) or "#" in target or "@" in urlsplit(target).netloc:
                    return _json({"error": "invalid_request"}, 400)
                code = str(uuid.uuid4())
                self._codes[code] = query.get("nonce", "")
                back = urlsplit(target)
                values = [*parse_qsl(back.query), ("code", code), ("state", query.get("state", ""))]
                location = urlunsplit(back._replace(query=urlencode(values)))
                return Response(302, Headers({"location": location}))
            case "/keys":
                key = self.public_key()
                return _json({"keys": [{**key.jwk, "kid": key.key_id, "alg": key.algorithm}]})
            case "/token":
                grant = first("grant_type")
                service = grant == "client_credentials" or grant.endswith(":jwt-bearer")
                used = first("refresh_token").removeprefix("refresh-")
                if grant == "refresh_token" and used.isdigit() and int(used) <= self._ended:
                    return _json({"error": "invalid_grant"}, 400)
                code = first("code")
                nonce = self._codes.pop(code, self.nonce)
                self._count += 1
                resources = body.get("resource")
                if service:
                    access = self.service_token(
                        self.client_id, resources[0] if resources else self.client_id
                    )
                else:
                    extra: dict[str, Any] = {"jti": str(self._count)}
                    if resources:
                        extra["aud"] = resources
                    access = self.token(extra)
                return _json(
                    {
                        "access_token": access,
                        "id_token": self.token(
                            {"aud": self.client_id, "nonce": nonce}, {"typ": "JWT"}
                        ),
                        "refresh_token": f"refresh-{self._count}",
                        "token_type": "Bearer",
                        "expires_in": 300,
                    }
                )
            case "/introspect":
                try:
                    claims = ZitadelJwt(clock=self.clock).verify(
                        first("token"), lambda kid: [self.public_key()]
                    )
                except ZitadelAuthError:
                    return _json({"active": False})
                return _json({**claims, "active": True})
            case "/revoke":
                self.revoked.append(first("token"))
                return Response(200)
        return Response(404)
