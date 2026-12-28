"""JWT signing and checking, JWE decryption and JWK thumbprints."""

from __future__ import annotations

import hashlib
import json
import re
from collections.abc import Callable, Iterable, Mapping
from dataclasses import dataclass
from typing import Any, Protocol

from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec, ed25519, padding, rsa
from cryptography.hazmat.primitives.asymmetric.utils import (
    decode_dss_signature,
    encode_dss_signature,
)
from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from cryptography.hazmat.primitives.keywrap import aes_key_unwrap

from zitadel_auth.failure.failure import ZitadelAuthError, config_invalid
from zitadel_auth.identifier.identifier import ZitadelKeyId
from zitadel_auth.internal.text import b64url, from_b64url, parse_json, to_json
from zitadel_auth.port.port import ZitadelClock, system_clock

# The largest time in seconds that is read, as in each Zitadel library.
_MAX_SECONDS = 1e15
_PRIVATE_MEMBERS = ("d", "p", "q", "dp", "dq", "qi", "oth", "k")
_CURVES = {"P-256": (ec.SECP256R1, 32), "P-384": (ec.SECP384R1, 48), "P-521": (ec.SECP521R1, 66)}
_HASHES: dict[str, Callable[[], hashes.HashAlgorithm]] = {
    "RS256": hashes.SHA256,
    "PS256": hashes.SHA256,
    "ES256": hashes.SHA256,
    "ES384": hashes.SHA384,
}
_EC_ALGORITHMS = {"ES256": "P-256", "ES384": "P-384"}
_ALGORITHMS = ("RS256", "PS256", "ES256", "ES384", "EdDSA")


@dataclass(frozen=True)
class ZitadelPublicKey:
    jwk: Mapping[str, Any]
    algorithm: str
    key_id: str | None = None


class ZitadelSigner(Protocol):
    def sign(self, data: bytes) -> bytes: ...

    def public_key(self) -> ZitadelPublicKey: ...


class ZitadelAlgorithm(Protocol):
    @property
    def name(self) -> str: ...

    def verify(self, key: ZitadelPublicKey, data: bytes, signature: bytes) -> bool: ...


class ZitadelDecrypter(Protocol):
    def decrypt(self, token: str) -> str: ...


def usable_jwk(jwk: Mapping[str, Any]) -> bool:
    """A public key without private members, of a known kind and a safe form."""
    if any(name in jwk for name in _PRIVATE_MEMBERS):
        return False

    def size(value: Any) -> int:
        return len(from_b64url(value))

    try:
        if jwk.get("kty") == "RSA":
            e = int.from_bytes(from_b64url(jwk.get("e")), "big")  # type: ignore[arg-type]
            return size(jwk.get("n")) > 0 and 3 <= e <= 0x7FFFFFFF and e % 2 == 1
        if jwk.get("kty") == "EC":
            curve = _CURVES.get(str(jwk.get("crv")))
            return curve is not None and size(jwk.get("x")) == size(jwk.get("y")) == curve[1]
        return jwk.get("kty") == "OKP" and size(jwk.get("x")) == 32
    except (ValueError, TypeError):
        return False


def _integer(value: str) -> int:
    return int.from_bytes(from_b64url(value), "big")


@dataclass(frozen=True)
class _Standard:
    name: str

    def verify(self, key: ZitadelPublicKey, data: bytes, signature: bytes) -> bool:
        jwk = key.jwk
        if key.algorithm != self.name or not usable_jwk(jwk):
            return False
        try:
            if self.name in ("RS256", "PS256"):
                if jwk["kty"] != "RSA":
                    return False
                public = rsa.RSAPublicNumbers(_integer(jwk["e"]), _integer(jwk["n"])).public_key()
                if public.key_size < 2048:  # RFC 8725
                    return False
                pad: padding.AsymmetricPadding = padding.PKCS1v15()
                if self.name == "PS256":
                    pad = padding.PSS(padding.MGF1(hashes.SHA256()), 32)
                public.verify(signature, data, pad, _HASHES[self.name]())
            elif self.name in _EC_ALGORITHMS:
                crv = _EC_ALGORITHMS[self.name]
                if jwk["kty"] != "EC" or jwk.get("crv") != crv:
                    return False
                curve, length = _CURVES[crv]
                if len(signature) != 2 * length:
                    return False
                numbers = ec.EllipticCurvePublicNumbers(
                    _integer(jwk["x"]), _integer(jwk["y"]), curve()
                )
                der = encode_dss_signature(
                    int.from_bytes(signature[:length], "big"),
                    int.from_bytes(signature[length:], "big"),
                )
                numbers.public_key().verify(der, data, ec.ECDSA(_HASHES[self.name]()))
            else:
                if jwk["kty"] != "OKP" or jwk.get("crv") != "Ed25519":
                    return False
                ed25519.Ed25519PublicKey.from_public_bytes(from_b64url(jwk["x"])).verify(
                    signature, data
                )
            return True
        except (InvalidSignature, ValueError, KeyError, TypeError):
            return False


STANDARD_ALGORITHMS: tuple[ZitadelAlgorithm, ...] = tuple(_Standard(n) for n in _ALGORITHMS)
ZitadelStandardAlgorithms = STANDARD_ALGORITHMS


def _load_private(pem: str) -> Any:
    text = pem.strip()
    if not text.startswith(("-----BEGIN PRIVATE KEY-----", "-----BEGIN RSA PRIVATE KEY-----")):
        raise ValueError("not a PKCS8 or PKCS1 key")
    key = serialization.load_pem_private_key(text.encode(), password=None)
    if isinstance(key, rsa.RSAPrivateKey) and key.key_size < 2048:
        raise ValueError("RSA key is too short")
    return key


def _fixed(number: int, size: int = 0) -> str:
    return b64url(number.to_bytes(size or (number.bit_length() + 7) // 8, "big"))


class ZitadelPemSigner:
    """Signs with a private key in PEM form (PKCS8, or PKCS1 for RSA)."""

    def __init__(self, pem: str, *, algorithm: str = "RS256", key_id: str | None = None) -> None:
        if "PRIVATE KEY" not in pem or algorithm not in _ALGORITHMS:
            raise config_invalid("signer")
        self._algorithm = algorithm
        try:
            key = _load_private(pem)
            jwk: dict[str, Any]
            if algorithm in ("RS256", "PS256") and isinstance(key, rsa.RSAPrivateKey):
                n = key.public_key().public_numbers()
                jwk = {"kty": "RSA", "n": _fixed(n.n), "e": _fixed(n.e)}
            elif algorithm in _EC_ALGORITHMS and isinstance(key, ec.EllipticCurvePrivateKey):
                crv = _EC_ALGORITHMS[algorithm]
                curve, length = _CURVES[crv]
                if not isinstance(key.curve, curve):
                    raise ValueError("wrong curve")
                p = key.public_key().public_numbers()
                jwk = {"kty": "EC", "crv": crv, "x": _fixed(p.x, length), "y": _fixed(p.y, length)}
            elif algorithm == "EdDSA" and isinstance(key, ed25519.Ed25519PrivateKey):
                raw = key.public_key().public_bytes_raw()
                jwk = {"kty": "OKP", "crv": "Ed25519", "x": b64url(raw)}
            else:
                raise ValueError("the key does not fit the algorithm")
        except Exception as cause:
            raise config_invalid("signer", cause) from cause
        self._key = key
        jwk["alg"] = algorithm
        self._public = ZitadelPublicKey(jwk, algorithm, key_id)

    def sign(self, data: bytes) -> bytes:
        if self._algorithm in ("RS256", "PS256"):
            pad: padding.AsymmetricPadding = padding.PKCS1v15()
            if self._algorithm == "PS256":
                pad = padding.PSS(padding.MGF1(hashes.SHA256()), 32)
            return bytes(self._key.sign(data, pad, hashes.SHA256()))
        if self._algorithm in _EC_ALGORITHMS:
            length = _CURVES[_EC_ALGORITHMS[self._algorithm]][1]
            r, s = decode_dss_signature(self._key.sign(data, ec.ECDSA(_HASHES[self._algorithm]())))
            return r.to_bytes(length, "big") + s.to_bytes(length, "big")
        return bytes(self._key.sign(data))

    def public_key(self) -> ZitadelPublicKey:
        return self._public

    def __repr__(self) -> str:
        return f"{type(self).__name__}({self._algorithm})"


class ZitadelKeyFileSigner(ZitadelPemSigner):
    """Signs with a ZITADEL key file (JSON with ``key``, ``keyId`` and the subject)."""

    def __init__(self, content: str) -> None:
        try:
            file = json.loads(content)
        except ValueError:
            file = None
        file = file if isinstance(file, dict) else {}
        user_id = file.get("userId")
        subject = file.get("clientId") if user_id is None else user_id
        key, key_id = file.get("key"), file.get("keyId")
        if not (isinstance(key, str) and isinstance(key_id, str) and isinstance(subject, str)):
            raise config_invalid("keyFile")
        super().__init__(key, algorithm="RS256", key_id=ZitadelKeyId.from_string(key_id))
        self.subject = subject


def _number(value: int) -> bytes:
    return value.to_bytes(4, "big")


def _concat_kdf(secret: bytes, header: Mapping[str, Any]) -> bytes:
    # The Concat KDF of RFC 7518 section 4.6, one round for a key of 256 bits.
    def party(name: str) -> bytes:
        if name not in header:
            return b""
        value = header[name]
        if not isinstance(value, str):
            raise ValueError("not text")
        return from_b64url(value)

    def sized(value: bytes) -> bytes:
        return _number(len(value)) + value

    data = (
        _number(1)
        + secret
        + sized(b"ECDH-ES+A256KW")
        + sized(party("apu"))
        + sized(party("apv"))
        + _number(256)
    )
    return hashlib.sha256(data).digest()


def _record(value: str) -> dict[str, Any]:
    parsed = parse_json(from_b64url(value))
    if not isinstance(parsed, dict):
        raise ValueError("not an object")
    return parsed


class ZitadelPemDecrypter:
    """Opens an encrypted token (JWE compact, A256GCM) with a private key."""

    def __init__(self, pem: str, *, algorithm: str = "RSA-OAEP-256") -> None:
        if "PRIVATE KEY" not in pem or algorithm not in ("RSA-OAEP-256", "ECDH-ES+A256KW"):
            raise config_invalid("decrypter")
        self._algorithm = algorithm
        try:
            key = _load_private(pem)
            wanted = (
                rsa.RSAPrivateKey if algorithm == "RSA-OAEP-256" else ec.EllipticCurvePrivateKey
            )
            if not isinstance(key, wanted):
                raise ValueError("the key does not fit the algorithm")
            if isinstance(key, ec.EllipticCurvePrivateKey) and not isinstance(
                key.curve, ec.SECP256R1
            ):
                raise ValueError("wrong curve")
        except Exception as cause:
            raise config_invalid("decrypter", cause) from cause
        self._key = key

    def decrypt(self, token: str) -> str:
        try:
            # 1. Five parts, each in canonical base64url. Only these four characters are removed.
            parts = token.strip(" \t\r\n").split(".")
            if len(parts) != 5:
                raise ValueError("malformed")
            _, wrapped, iv, ciphertext, tag = [from_b64url(part) for part in parts]
            # 2. The header.
            header = _record(parts[0])
            if (
                "crit" in header
                or "zip" in header
                or header.get("enc") != "A256GCM"
                or len(iv) != 12
                or len(tag) != 16
            ):
                raise ValueError("header")
            # 3. The content key.
            content = self._content_key(header, wrapped)
            # 4. The content, with the header as additional data.
            plain = AESGCM(content).decrypt(iv, ciphertext + tag, parts[0].encode("ascii"))
            return plain.decode("utf-8")
        except Exception as cause:
            raise ZitadelAuthError("token_invalid", cause=cause) from cause

    def _content_key(self, header: Mapping[str, Any], wrapped: bytes) -> bytes:
        alg = header.get("alg")
        if alg == "RSA-OAEP-256" and self._algorithm == alg:
            raw = self._key.decrypt(  # type: ignore[union-attr]
                wrapped,
                padding.OAEP(padding.MGF1(hashes.SHA256()), hashes.SHA256(), None),
            )
            if len(raw) != 32:
                raise ValueError("content key")
            return bytes(raw)
        epk = header.get("epk")
        if (
            alg != "ECDH-ES+A256KW"
            or self._algorithm != alg
            or not isinstance(epk, dict)
            or epk.get("kty") != "EC"
            or epk.get("crv") != "P-256"
            or "d" in epk
            or len(from_b64url(epk.get("x"))) != 32  # type: ignore[arg-type]
            or len(from_b64url(epk.get("y"))) != 32  # type: ignore[arg-type]
            or len(wrapped) != 40
        ):
            raise ValueError("algorithm")
        # Loading refuses a point that is not on the curve.
        peer = ec.EllipticCurvePublicNumbers(
            _integer(epk["x"]), _integer(epk["y"]), ec.SECP256R1()
        ).public_key()
        secret = self._key.exchange(ec.ECDH(), peer)  # type: ignore[union-attr]
        key = aes_key_unwrap(_concat_kdf(secret, header), wrapped)
        if len(key) != 32:
            raise ValueError("content key")
        return key


ZitadelClaims = dict[str, Any]


def _is_time(value: Any) -> bool:
    return type(value) in (int, float) and abs(value) < _MAX_SECONDS


def _media_type(value: str) -> str:
    return re.sub(r"^application/", "", value.lower())


def has_type_or_none(token: str, types: Iterable[str]) -> bool:
    """
    Whether the header of a token names one of these types, in any case, or none.
    Use it only after the token was verified.
    """
    header = _record(token.split(".")[0])
    if "typ" not in header:
        return True
    typ = header["typ"]
    return isinstance(typ, str) and _media_type(typ) in types


def _unsigned(name: str) -> bool:
    return name.lower() == "none" or name.lower().startswith("hs")


def _invalid(reason: str) -> ZitadelAuthError:
    return ZitadelAuthError("token_invalid", cause=ValueError(reason))


KeyResolver = Callable[[str | None], Iterable[ZitadelPublicKey]]


class ZitadelJwt:
    """Signs and verifies compact JWS tokens. ``alg`` is never taken from the key's owner."""

    def __init__(
        self,
        *,
        algorithms: Iterable[ZitadelAlgorithm] | None = None,
        clock: ZitadelClock = system_clock,
        leeway_seconds: float = 60,
    ) -> None:
        self._algorithms = tuple(STANDARD_ALGORITHMS if algorithms is None else algorithms)
        self._clock = clock
        self._leeway = leeway_seconds

    @staticmethod
    def looks_like(token: str) -> bool:
        return re.fullmatch(r"[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+", token) is not None

    @staticmethod
    def peek(token: str) -> ZitadelClaims:
        """The claims of a token that is not checked."""
        try:
            return _record(token.split(".")[1])
        except (ValueError, IndexError) as error:
            raise _invalid("malformed") from error

    def sign(
        self,
        claims: Mapping[str, Any],
        signer: ZitadelSigner,
        header: Mapping[str, Any] | None = None,
    ) -> str:
        key = signer.public_key()
        head: dict[str, Any] = {"typ": "JWT", **(header or {}), "alg": key.algorithm}
        if key.key_id:
            head["kid"] = str(key.key_id)
        data = f"{b64url(to_json(head))}.{b64url(to_json(dict(claims)))}"
        return f"{data}.{b64url(signer.sign(data.encode()))}"

    def verify(
        self,
        token: str,
        keys: KeyResolver,
        *,
        issuer: str | None = None,
        audiences: Iterable[str] | None = None,
        types: Iterable[str] | None = None,
        require_expiry: bool = True,
    ) -> ZitadelClaims:
        parts = token.split(".")
        if len(parts) != 3:
            raise _invalid("malformed")
        head, body, signature = parts
        try:
            header = _record(head)
            claims = _record(body)
            raw = from_b64url(signature)
        except (ValueError, RecursionError) as error:
            raise _invalid("malformed") from error
        found = next((a for a in self._algorithms if a.name == header.get("alg")), None)
        if found is None or _unsigned(found.name) or "crit" in header:
            raise _invalid("algorithm")
        kid = header.get("kid") if isinstance(header.get("kid"), str) else None
        data = f"{head}.{body}".encode()
        if not any(
            (kid is None or key.key_id is None or key.key_id == kid)
            and found.verify(key, data, raw)
            for key in keys(kid)
        ):
            raise _invalid("signature")
        self._check(header, claims, issuer, audiences, types, require_expiry)
        return claims

    def _check(
        self,
        header: Mapping[str, Any],
        claims: Mapping[str, Any],
        issuer: str | None,
        audiences: Iterable[str] | None,
        types: Iterable[str] | None,
        require_expiry: bool,
    ) -> None:
        now = self._clock.now()
        if "exp" not in claims:
            if require_expiry:
                raise _invalid("exp")
        elif not _is_time(claims["exp"]):
            raise _invalid("exp")
        elif now >= claims["exp"] + self._leeway:
            raise ZitadelAuthError("token_expired")
        for name in ("nbf", "iat"):
            if name in claims:
                value = claims[name]
                if not _is_time(value) or now < value - self._leeway:
                    raise _invalid(name)
        if types is not None:
            typ = header.get("typ")
            found = _media_type(typ) if isinstance(typ, str) else ""
            if found not in [_media_type(t) for t in types]:
                raise _invalid("typ")
        if issuer is not None and claims.get("iss") != issuer:
            raise _invalid("iss")
        if audiences is not None:
            aud = claims.get("aud")
            listed = aud if isinstance(aud, list) else [aud]
            if not any(value in listed for value in audiences):
                raise _invalid("aud")


class ZitadelThumbprint:
    """The JWK thumbprint of RFC 7638."""

    _MEMBERS = {
        "RSA": ("e", "kty", "n"),
        "EC": ("crv", "kty", "x", "y"),
        "OKP": ("crv", "kty", "x"),
    }

    @staticmethod
    def of(key: ZitadelPublicKey) -> str:
        names = ZitadelThumbprint._MEMBERS.get(str(key.jwk.get("kty")))
        if names is None:
            raise config_invalid("key")
        text = to_json({name: key.jwk[name] for name in names if name in key.jwk})
        return b64url(hashlib.sha256(text.encode("utf-8", "surrogatepass")).digest())
