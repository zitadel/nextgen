"""A fake issuer with an application, shared by the tests."""

from __future__ import annotations

import json
import os
from collections.abc import Mapping
from typing import Any
from urllib.parse import parse_qs, urlencode, urlsplit

from cryptography.hazmat.primitives import hashes, hmac, padding, serialization
from cryptography.hazmat.primitives.asymmetric import ec, ed25519, rsa
from cryptography.hazmat.primitives.asymmetric import padding as rsa_padding
from cryptography.hazmat.primitives.asymmetric.utils import decode_dss_signature
from cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes
from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from cryptography.hazmat.primitives.keywrap import aes_key_wrap

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelLifetime
from zitadel_auth.credential.credential import ZitadelPublicCredential
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelRefreshToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelTokenClient, ZitadelTokenRenewer, ZitadelTokenSet
from zitadel_auth.internal.text import b64url, from_b64url
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.port import create_services
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.session.session import ZitadelUserSession
from zitadel_auth.session.sources import ZitadelCookieSession, ZitadelHostedSession
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

APP = "https://app.example.com"


class Clock:
    def __init__(self, now: float) -> None:
        self.time = now

    def now(self) -> float:
        return self.time


def json_response(body: Any, status: int = 200) -> Response:
    return Response(
        status, Headers({"content-type": "application/json"}), json.dumps(body).encode()
    )


def world(config: dict[str, Any] | None = None, **options: Any) -> tuple[Any, Any]:
    issuer = ZitadelFakeIssuer()
    options.setdefault("transport", issuer)
    options.setdefault("clock", issuer.clock)
    return issuer, ZitadelAuth(issuer.config(**(config or {})), ZitadelAuthOptions(**options))


def code_of(work: Any) -> str | None:
    try:
        work()
    except ZitadelAuthError as error:
        return str(error.code)
    return None


def answer(body: Any, status: int = 200, headers: dict[str, str] | None = None) -> Response:
    return Response(status, Headers(headers or {}), json.dumps(body).encode())


def cookie_header(cookies: Any) -> str:
    pairs = [c.split(";")[0] for c in cookies]
    return "; ".join(p for p in pairs if not p.endswith("="))


def get(path: str, cookies: Any = (), headers: dict[str, str] | None = None) -> Request:
    all_headers = Headers(headers or {})
    if "accept" not in all_headers:
        all_headers.set("accept", "text/html")
    if cookies:
        all_headers.set("cookie", cookie_header(cookies))
    return Request(f"{APP}{path}", "GET", all_headers)


def post(
    path: str,
    form: dict[str, str] | None = None,
    cookies: Any = (),
    headers: dict[str, str] | None = None,
) -> Request:
    all_headers = Headers(
        {"content-type": "application/x-www-form-urlencoded", "origin": APP, **(headers or {})}
    )
    if cookies:
        all_headers.set("cookie", cookie_header(cookies))
    return Request(f"{APP}{path}", "POST", all_headers, urlencode(form or {}).encode())


def bearer(token: str, path: str = "/api") -> Request:
    return Request(f"{APP}{path}", "GET", Headers({"authorization": f"Bearer {token}"}))


def query(address: str) -> dict[str, str]:
    return {k: v[0] for k, v in parse_qs(urlsplit(address).query).items()}


def log_in(issuer: Any, auth: Any, start: Any = None) -> Any:
    """The whole login at the fake issuer; returns the login result."""
    redirect = auth.login.start(start)
    back = issuer(Request(redirect.location)).headers.get("location")
    callback = Request(back, "GET", Headers({"cookie": cookie_header(redirect.cookies)}))
    return auth.login.finish(callback)


# The clock, login and server that the session tests share.
LIFETIME = ZitadelLifetime(3600, 4 * 3600)
OWN = "__Host-zitadel_session_abc"
SHARED = "__Host-zitadel_session"
LIVE = {
    "session_id": "s",
    "project_id": "abc",
    "user_id": "ada",
    "expires_at": "2100-01-01T00:00:00Z",
    "user": {"identifier": "ada@example.com", "identifier_property": "email", "display": "Ada"},
}


def sealer() -> ZitadelSealer:
    return ZitadelSealer([ZitadelSecret("s" * 32)])


def cookie_source(clock: Clock) -> ZitadelCookieSession:
    return ZitadelCookieSession(sealer=sealer(), lifetime=LIFETIME, clock=clock)


def renewer(
    clock: Clock, status: int, body: dict[str, Any], calls: list[Request] | None = None
) -> ZitadelTokenRenewer:
    def transport(request: Request, timeout: float) -> Response:
        if calls is not None:
            calls.append(request)
        return Response(
            status, Headers({"content-type": "application/json"}), json.dumps(body).encode()
        )

    services = create_services(transport=transport, clock=clock)
    metadata = ZitadelServerMetadata(
        issuer="https://id.example.com", token_endpoint="https://id.example.com/token"
    )
    client = ZitadelTokenClient(
        metadata=lambda: metadata,
        credential=ZitadelPublicCredential("app"),
        services=services,
        client_id="app",
    )
    return ZitadelTokenRenewer(client, sealer(), services)


def login(clock: Clock, **changes: Any) -> ZitadelUserSession:
    fields: dict[str, Any] = {
        "id": "s1",
        "user_id": "ada",
        "server_session_id": "z1",
        "created_at": clock.now(),
        "last_used": clock.now(),
        "claims": {"auth_time": clock.now()},
        "tokens": ZitadelTokenSet(
            access_token=ZitadelAccessToken("access-old"),
            refresh_token=ZitadelRefreshToken("refresh-old"),
            expires_at=clock.now() + 600,
        ),
    }
    return ZitadelUserSession(clock=clock, **{**fields, **changes})


def browser(cookies: Any) -> Request:
    pairs = [c.split(";")[0] for c in cookies]
    pairs = [p for p in pairs if not p.endswith("=")]
    return Request("https://app.example.com/", "GET", Headers({"cookie": "; ".join(pairs)}))


class Zitadel:
    """The session server: its status and body are those of GET sessions/me."""

    def __init__(self, status: int = 200, body: Any = None) -> None:
        self.status = status
        self.body = LIVE if body is None else body
        self.calls: list[str] = []

    def __call__(self, sent: Request, timeout: float) -> Response:
        path = sent.url.split("example.com", 1)[1]
        self.calls.append(f"{sent.method} {path}")
        if path.endswith("/csrf"):
            return Response(200, Headers(), b'{"csrf_token":"c"}')
        if sent.method == "DELETE":
            return Response(204 if sent.headers.get("x-zitadel-csrf") == "c" else 403)
        return Response(self.status, Headers(), json.dumps(self.body).encode())


def hosted(server: Any, **options: Any) -> ZitadelHostedSession:
    source = ZitadelHostedSession(
        project_id="abc", project_secret=ZitadelSecret("x"), transport=server
    )
    return source.for_server("https://id.example.com", False, **options)


def pem_of(key: Any) -> str:
    return key.private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    ).decode()


def coordinates(key: Any) -> dict[str, str]:
    numbers = key.public_key().public_numbers()
    size = (key.curve.key_size + 7) // 8
    return {
        "x": b64url(numbers.x.to_bytes(size, "big")),
        "y": b64url(numbers.y.to_bytes(size, "big")),
    }


def signed(content: str, key: ed25519.Ed25519PrivateKey | ec.EllipticCurvePrivateKey) -> str:
    if isinstance(key, ed25519.Ed25519PrivateKey):
        signature = key.sign(content.encode())
    else:
        r, s = decode_dss_signature(key.sign(content.encode(), ec.ECDSA(hashes.SHA256())))
        signature = r.to_bytes(32, "big") + s.to_bytes(32, "big")
    return f"{content}.{b64url(signature)}"


def _party(header: Mapping[str, Any], name: str) -> bytes:
    try:
        return from_b64url(header.get(name, ""))
    except ValueError:
        return b""


def _framed(value: bytes) -> bytes:
    return len(value).to_bytes(4, "big") + value


def _derived(secret: bytes, algorithm: str, header: Mapping[str, Any], size: int) -> bytes:
    digest = hashes.Hash(hashes.SHA256())
    digest.update(
        (1).to_bytes(4, "big")
        + secret
        + _framed(algorithm.encode())
        + _framed(_party(header, "apu"))
        + _framed(_party(header, "apv"))
        + (size * 8).to_bytes(4, "big")
    )
    return digest.finalize()[:size]


def _sealed(enc: Any, key: bytes, iv: bytes, plaintext: bytes, extra: bytes) -> tuple[bytes, bytes]:
    if enc != "A128CBC-HS256":
        sealed = AESGCM(key).encrypt(iv, plaintext, extra)
        return sealed[:-16], sealed[-16:]
    half = len(key) // 2
    padder = padding.PKCS7(128).padder()
    encryptor = Cipher(algorithms.AES(key[half:]), modes.CBC(iv)).encryptor()
    ciphertext = encryptor.update(padder.update(plaintext) + padder.finalize())
    ciphertext += encryptor.finalize()
    mac = hmac.HMAC(key[:half], hashes.SHA256())
    mac.update(extra + iv + ciphertext + (len(extra) * 8).to_bytes(8, "big"))
    return ciphertext, mac.finalize()[:half]


def encrypted(
    header: Any,
    recipient: rsa.RSAPrivateKey | ec.EllipticCurvePrivateKey,
    *,
    size: int = 32,
    iv_size: int = 12,
) -> list[str]:
    """The five parts of a compact JWE of ``hello``; ``header["epk"]`` turns the key into its JWK."""
    written = header
    if isinstance(recipient, rsa.RSAPrivateKey):
        content = os.urandom(size)
        scheme = (
            rsa_padding.PKCS1v15()
            if header and header["alg"] == "RSA1_5"
            else rsa_padding.OAEP(rsa_padding.MGF1(hashes.SHA256()), hashes.SHA256(), None)
        )
        wrapped = recipient.public_key().encrypt(content, scheme)
    else:
        ephemeral = ec.generate_private_key(ec.SECP256R1())
        secret = ephemeral.exchange(ec.ECDH(), recipient.public_key())
        if "epk" in header:
            jwk = {"kty": "EC", "crv": "P-256", **coordinates(ephemeral)}
            written = {**header, "epk": header["epk"](jwk)}
        if header["alg"] == "ECDH-ES":
            content = _derived(secret, header["enc"], header, size)
            wrapped = b""
        else:
            content = os.urandom(size)
            wrapped = aes_key_wrap(_derived(secret, header["alg"], header, 32), content)
    first = b64url(json.dumps(written, separators=(",", ":")))
    iv = os.urandom(iv_size)
    enc = header.get("enc") if header else None
    ciphertext, tag = _sealed(enc, content, iv, b"hello", first.encode())
    return [first, b64url(wrapped), b64url(iv), b64url(ciphertext), b64url(tag)]
