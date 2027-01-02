"""DPoP (RFC 9449): proofs on the way out, and their check at an API."""

from __future__ import annotations

import hashlib
import json
import math
import re
import secrets
from collections.abc import Mapping, Sequence
from dataclasses import dataclass, replace
from typing import Any, TypeGuard
from urllib.parse import urlsplit

from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError, ZitadelChallenge, config_invalid
from zitadel_auth.internal.text import b64url, from_b64url, normal_path, origin, parse_json
from zitadel_auth.jose.jose import (
    STANDARD_ALGORITHMS,
    ZitadelJwt,
    ZitadelPublicKey,
    ZitadelSigner,
    ZitadelThumbprint,
    usable_jwk,
)
from zitadel_auth.port.port import ZitadelClock, ZitadelQuota, ZitadelRandom, system_clock
from zitadel_auth.port.transport import Headers, Request
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.proof.signature import ZitadelProofChecker

_PROOF_TYPE = "dpop+jwt"
_NONCE_PURPOSE = "dpop-nonce"
# The most that the MCP DPoP profile allows.
_MAX_WINDOW = 5 * 60
# A proof with an RSA key of 4096 bits fits.
_MAX_PROOF = 4 * 1024
_DEFAULT_ALGORITHMS = ("RS256", "PS256", "ES256", "ES384", "EdDSA")
_PRIVATE = ("d", "p", "q", "dp", "dq", "qi", "oth", "k")
_PUBLIC = {"RSA": ("kty", "n", "e"), "EC": ("kty", "crv", "x", "y"), "OKP": ("kty", "crv", "x")}
_SENDER_KEYS = {"ES256": ("EC", "P-256"), "EdDSA": ("OKP", "Ed25519")}
_UNRESERVED = re.compile(r"[A-Za-z0-9\-_.~$&+=:@]")


def _refused(
    name: str, code: str = "proof_invalid", headers: Headers | None = None
) -> ZitadelAuthError:
    error = ZitadelAuthError(code, server_error=name, standard="RFC 9449")
    if headers is not None:
        error.headers = headers  # type: ignore[attr-defined]
    return error


def _sha256(text: str) -> str:
    return b64url(hashlib.sha256(text.encode("utf-8", "surrogatepass")).digest())


def _segment(value: str) -> str:
    out = ""
    at = 0
    while at < len(value):
        char = value[at]
        if char == "%":
            pair = value[at + 1 : at + 3]
            if not re.fullmatch(r"[0-9A-Fa-f]{2}", pair):
                return value
            char = chr(int(pair, 16))
            at += 2
        out += char if _UNRESERVED.fullmatch(char) else f"%{ord(char):02X}"
        at += 1
    return out


def _target(url: str) -> str:
    path = normal_path(urlsplit(url).path)
    return origin(url) + "/".join(_segment(s) for s in path.split("/"))


def _public_jwk(value: Any) -> dict[str, str] | None:
    if not isinstance(value, dict):
        return None
    names = _PUBLIC.get(str(value.get("kty")))
    if names is None or any(name in value for name in _PRIVATE):
        return None
    if not all(isinstance(value.get(name), str) for name in names):
        return None
    jwk = {name: value[name] for name in names}
    return jwk if usable_jwk(jwk) else None


class ZitadelDPoPSender:
    """Adds a proof to a request, made with an ES256 or Ed25519 key."""

    def __init__(
        self,
        signer: ZitadelSigner,
        *,
        clock: ZitadelClock = system_clock,
        random: ZitadelRandom = secrets.token_bytes,
    ) -> None:
        if not callable(getattr(signer, "public_key", None)):
            raise config_invalid("dpop")
        self._signer = signer
        self._clock = clock
        self._random = random
        key = signer.public_key()
        want = _SENDER_KEYS.get(key.algorithm)
        jwk = _public_jwk(
            {k: v for k, v in key.jwk.items() if k not in ("alg", "key_ops", "ext", "use", "kid")}
        )
        if want is None or jwk is None or jwk["kty"] != want[0] or jwk["crv"] != want[1]:
            raise config_invalid("dpop")
        self._algorithm = key.algorithm
        self._jwk = jwk

    def thumbprint(self) -> str:
        return ZitadelThumbprint.of(ZitadelPublicKey(self._jwk, self._algorithm))

    def algorithm(self) -> str:
        return self._algorithm

    def prove(
        self, request: Request, token: ZitadelAccessToken | None, nonce: str | None = None
    ) -> Request:
        claims: dict[str, Any] = {
            "htm": request.method,
            "htu": _target(request.url),
            "iat": int(self._clock.now()),
            "jti": b64url(self._random(16)),
        }
        if nonce:
            claims["nonce"] = nonce
        if token is not None:
            claims["ath"] = _sha256(token.reveal())
        signed = ZitadelJwt(clock=self._clock).sign(
            claims, self._signer, {"typ": _PROOF_TYPE, "jwk": self._jwk}
        )
        out = replace(request, headers=request.headers.copy())
        out.headers.set("dpop", signed)
        if token is not None:
            out.headers.set("authorization", f"DPoP {token.reveal()}")
        return out


def _object(part: str) -> dict[str, Any]:
    value = parse_json(from_b64url(part))
    if not isinstance(value, dict):
        raise ValueError("not an object")
    return value


def _open(proof: str, accepted: Sequence[str]) -> tuple[dict[str, Any], ZitadelPublicKey]:
    head, body, signature = proof.split(".")
    header = _object(head)
    jwk = _public_jwk(header.get("jwk"))
    found = next((a for a in STANDARD_ALGORITHMS if a.name == header.get("alg")), None)
    if (
        header.get("typ") != _PROOF_TYPE
        or "crit" in header
        or jwk is None
        or found is None
        or found.name not in accepted
    ):
        raise ValueError("header")
    key = ZitadelPublicKey(jwk, found.name)
    if not found.verify(key, f"{head}.{body}".encode("ascii"), from_b64url(signature)):
        raise ValueError("signature")
    return _object(body), key


def _jkt(claims: Mapping[str, Any]) -> str | None:
    cnf = claims.get("cnf")
    value = cnf.get("jkt") if isinstance(cnf, dict) else None
    return value if isinstance(value, str) and value else None


def _same_target(htu: str, url: str) -> bool:
    try:
        parts = urlsplit(htu)
        if not parts.scheme or not parts.hostname or parts.username or parts.password:
            return False
        return _target(htu) == _target(url)
    except ValueError:
        return False


def _owner(claims: Mapping[str, Any], thumbprint: str) -> str:
    """The owner of a proof: one user and client. All libraries write the same text.

    A token without ``sub`` counts against its key, so that such tokens do not share one limit.
    """
    sub, client = claims.get("sub"), claims.get("client_id")
    kind, user = ("sub", sub) if isinstance(sub, str) and sub else ("jkt", thumbprint)
    issuer = claims.get("iss")
    return json.dumps(
        [
            kind,
            issuer if isinstance(issuer, str) else None,
            user,
            client if isinstance(client, str) else None,
        ],
        ensure_ascii=False,
        separators=(",", ":"),
    )


class ZitadelDPoPChecker:
    """Checks the proof of one request. ``allow_bearer`` also accepts unbound bearer tokens.

    ``max_proofs_per_user`` is the most unexpired proofs that one user and client can hold, by
    the ``iss``, ``sub`` and ``client_id`` of the token. The next one is ``proof_limit_reached``.
    """

    binds_key = True

    def __init__(
        self,
        replay: ZitadelReplayGuard,
        *,
        algorithms: Sequence[str] | None = None,
        window_seconds: float | None = None,
        nonce: ZitadelSealer | None = None,
        allow_bearer: bool = False,
        clock: ZitadelClock = system_clock,
        max_proofs_per_user: int = 5000,
    ) -> None:
        if not callable(getattr(replay, "first", None)):
            raise config_invalid("replayGuard")
        window = _MAX_WINDOW if window_seconds is None else window_seconds
        if not 0 < window <= _MAX_WINDOW:
            raise config_invalid("window")
        if nonce is not None and not callable(getattr(nonce, "seal", None)):
            raise config_invalid("nonce")
        names = tuple(_DEFAULT_ALGORITHMS if algorithms is None else algorithms)
        known = [a.name for a in STANDARD_ALGORITHMS]
        if not names or not all(name in known for name in names):
            raise config_invalid("algorithms")
        if type(max_proofs_per_user) is not int or max_proofs_per_user < 1:
            raise config_invalid("maxProofsPerUser")
        self.max_proofs_per_user = max_proofs_per_user
        self._replay = replay
        self._window = window
        self._nonce = nonce
        self._clock = clock
        self.algorithms = names
        self.allow_bearer = allow_bearer

    def check(self, request: Request, claims: Mapping[str, Any]) -> Headers:
        # Lines of the same name are joined with a comma, which no proof and no token holds.
        proof = request.headers.get("dpop")
        authorization = request.headers.get("authorization")
        if (
            proof is None
            or len(proof) > _MAX_PROOF
            or "," in proof
            or authorization is None
            or "," in authorization
        ):
            raise _refused("invalid_dpop_proof")
        scheme, _, rest = authorization.partition(" ")
        token = rest.strip()
        if scheme.lower() != "dpop" or not token:
            raise _refused("invalid_token")

        # The key that the proof carries, and the signature made with it.
        try:
            opened, key = _open(proof, self.algorithms)
        except Exception:
            raise _refused("invalid_dpop_proof") from None
        htm, htu = opened.get("htm"), opened.get("htu")
        iat, jti = opened.get("iat"), opened.get("jti")

        # The request that it was made for.
        if htm != request.method or not isinstance(htu, str) or not _same_target(htu, request.url):
            raise _refused("invalid_dpop_proof")

        # Its time and its ID.
        now = self._clock.now()
        if (
            not isinstance(iat, (int, float))
            or isinstance(iat, bool)
            or not now - self._window <= iat <= now + self._window
            or not isinstance(jti, str)
            or not jti
            or opened.get("ath") != _sha256(token)
        ):
            raise _refused("invalid_dpop_proof")

        # The binding of the token.
        thumbprint = ZitadelThumbprint.of(key)
        if _jkt(claims) != thumbprint:
            raise _refused("invalid_token")

        headers = self._check_nonce(opened.get("nonce"), now)

        # Last, so that only a proof that holds is used up. The entry must outlive
        # the last moment at which the proof is fresh.
        life = math.ceil(iat - now + self._window + 1)
        quota = ZitadelQuota(_owner(claims, thumbprint), self.max_proofs_per_user)
        if not self._replay.first("dpop", f"{thumbprint}.{jti}", life, quota):
            raise _refused("invalid_dpop_proof", "proof_repeated")
        return headers

    def _check_nonce(self, nonce: Any, now: float) -> Headers:
        headers = Headers()
        if self._nonce is None:
            return headers
        plain = self._nonce.open(_NONCE_PURPOSE, nonce) if isinstance(nonce, str) else None
        age = now - int(plain) if plain and re.fullmatch(r"[0-9]+", plain) else None
        if age is not None and abs(age) <= self._window and age <= self._window / 2:
            return headers
        headers.set("dpop-nonce", self._nonce.seal(_NONCE_PURPOSE, str(int(now))))
        if age is None or abs(age) > self._window:
            raise _refused("use_dpop_nonce", "proof_invalid", headers)
        return headers


@dataclass(frozen=True)
class SentToken:
    scheme: str = ""
    token: str | None = None
    invalid: bool = False

    def __repr__(self) -> str:
        return f"SentToken({self.scheme})"


def _scheme_of(value: str) -> str:
    name = value.strip().split(" ", 1)[0].lower()
    return "Bearer" if name == "bearer" else "DPoP" if name == "dpop" else ""


def read_token(request: Request) -> SentToken:
    """The token of the Authorization header. A token in the query is refused."""
    if "access_token" in request.query:
        return SentToken("Bearer", invalid=True)
    header = request.headers.get("authorization")
    if header is None:
        return SentToken()
    scheme = _scheme_of(header)
    if not scheme:
        # A second header is joined to the first one.
        second = any(_scheme_of(one) for one in header.split(",")[1:])
        return SentToken("Bearer", invalid=True) if second else SentToken()
    _, space, rest = header.partition(" ")
    token = rest.strip() if space else ""
    if not token or " " in token or "," in token:
        return SentToken(scheme, invalid=True)
    return SentToken(scheme, token)


def carries_token(request: Request) -> bool:
    """Whether a request names the Bearer or DPoP scheme in any Authorization header. Only the
    scheme counts, so an empty or malformed token counts too."""
    return any(
        _scheme_of(" ".join(value.split())) for value in request.headers.get_all("authorization")
    )


def scheme_checker(checkers: Sequence[ZitadelProofChecker]) -> ZitadelDPoPChecker | None:
    return next((c for c in checkers if _is_scheme(c)), None)


def _is_scheme(checker: ZitadelProofChecker) -> TypeGuard[ZitadelDPoPChecker]:
    return (
        getattr(checker, "binds_key", False) is True
        and hasattr(checker, "allow_bearer")
        and hasattr(checker, "algorithms")
    )


def allows_bearer(checkers: Sequence[ZitadelProofChecker]) -> bool:
    return not any(_is_scheme(c) and not c.allow_bearer for c in checkers)


def public_request(request: Request, address: str | None) -> Request:
    """The request at the public address of the API, never at the Host header."""
    parts = urlsplit(request.url)
    base = origin(request.url if address is None else address)
    query = f"?{parts.query}" if parts.query else ""
    return replace(request, url=f"{base}{parts.path}{query}")


@dataclass(frozen=True)
class Refusal:
    status: int
    name: str
    code: str
    cause: BaseException | None = None


def _refusal_status(code: str) -> int:
    if code == "proof_limit_reached":
        return 429
    return 503 if code in ("store_unavailable", "server_unavailable") else 401


def check_binding(
    request: Request,
    address: str | None,
    scheme: str,
    claims: Mapping[str, Any],
    checkers: Sequence[ZitadelProofChecker],
) -> tuple[Headers, Refusal | None]:
    headers = Headers()
    has_scheme = scheme_checker(checkers) is not None
    if scheme == "DPoP":
        refused = not has_scheme or _jkt(claims) is None
    else:
        # A token that is bound to a key is worthless without a check of that key.
        refused = ("cnf" in claims and (has_scheme or not any(c.binds_key for c in checkers))) or (
            has_scheme and not allows_bearer(checkers)
        )
    if refused:
        return headers, Refusal(401, "invalid_token", "proof_invalid")

    def collect(added: Headers | None) -> None:
        for name, value in added or Headers():
            headers.add(name, value)

    for checker in checkers:
        if _is_scheme(checker) and scheme != "DPoP":
            continue
        try:
            collect(checker.check(public_request(request, address), claims))
        except Exception as cause:
            collect(getattr(cause, "headers", None))
            known = cause if isinstance(cause, ZitadelAuthError) else None
            code = str(known.code) if known else "proof_invalid"
            name = (known.server_error if known and scheme == "DPoP" else None) or "invalid_token"
            status = _refusal_status(code)
            return headers, Refusal(status, name, code, cause)
    return headers, None


def binding_challenges(
    fields: Mapping[str, Any], scheme: str, checkers: Sequence[ZitadelProofChecker]
) -> list[ZitadelChallenge]:
    values = {k: v for k, v in fields.items() if k != "scheme"}
    found = scheme_checker(checkers)
    if found is None:
        return [ZitadelChallenge(scheme="Bearer", **values)]
    clean = {k: v for k, v in values.items() if k not in ("error", "error_description")}

    def dpop(of: Mapping[str, Any]) -> ZitadelChallenge:
        return ZitadelChallenge(**{**of, "scheme": "DPoP", "algs": tuple(found.algorithms)})

    if not allows_bearer(checkers):
        return [dpop(values)]
    if scheme == "DPoP":
        return [dpop(values), ZitadelChallenge(scheme="Bearer", **clean)]
    return [ZitadelChallenge(scheme="Bearer", **values), dpop(clean)]
