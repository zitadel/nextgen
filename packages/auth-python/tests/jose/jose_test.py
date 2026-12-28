import json
import time

import pytest
import vectors
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ec, ed25519, rsa

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.internal.text import b64url, to_json
from zitadel_auth.jose.jose import (
    ZitadelJwt,
    ZitadelKeyFileSigner,
    ZitadelPemDecrypter,
    ZitadelPemSigner,
    ZitadelPublicKey,
    ZitadelThumbprint,
    usable_jwk,
)

_JWT = vectors.load("jwt")
_JWE = vectors.load("jwe")


def _keys(jwks: list[dict]) -> list[ZitadelPublicKey]:
    return [
        ZitadelPublicKey(jwk=k, algorithm=k.get("alg"), key_id=k.get("kid"))
        for k in jwks
        if usable_jwk(k)
    ]


def _outcome(token: str, keys: list[ZitadelPublicKey]) -> str | None:
    try:
        ZitadelJwt(clock=vectors.Clock(_JWT["now"])).verify(token, lambda kid: keys)
    except ZitadelAuthError as error:
        return str(error.code)
    return None


@pytest.mark.parametrize("case", _JWT["refusedKeys"], ids=lambda c: c["name"])
def test_RefusedKeys(case: dict) -> None:
    assert _outcome(case["token"], _keys([case["jwk"]])) is not None


@pytest.mark.parametrize("case", _JWE["cases"], ids=lambda c: c["name"])
def test_JWEVectors(case: dict) -> None:
    decrypter = (
        ZitadelPemDecrypter(_JWE["ecPrivateKeyPem"], algorithm="ECDH-ES+A256KW")
        if case.get("key") == "ec"
        else ZitadelPemDecrypter(_JWE["privateKeyPem"])
    )
    if case["plaintext"] is None:
        with pytest.raises(ZitadelAuthError):
            decrypter.decrypt(case["token"])
    else:
        assert decrypter.decrypt(case["token"]) == case["plaintext"]


def test_PEMDecrypter() -> None:
    with pytest.raises(ZitadelAuthError):
        ZitadelPemDecrypter(_JWE["weakPrivateKeyPem"])


@pytest.mark.parametrize("case", vectors.load("thumbprint")["cases"])
def test_ThumbprintVectors(case: dict) -> None:
    assert (
        ZitadelThumbprint.of(ZitadelPublicKey(jwk=case["jwk"], algorithm="")) == case["thumbprint"]
    )


def _signer(algorithm: str) -> ZitadelPemSigner:
    if algorithm in ("RS256", "PS256"):
        key = rsa.generate_private_key(65537, 2048)
    elif algorithm == "EdDSA":
        key = ed25519.Ed25519PrivateKey.generate()
    else:
        curve = ec.SECP256R1() if algorithm == "ES256" else ec.SECP384R1()
        key = ec.generate_private_key(curve)
    pem = key.private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    )
    return ZitadelPemSigner(pem.decode(), algorithm=algorithm, key_id="k")


def _refusal(token: str, key: ZitadelPemSigner, **options) -> str:  # type: ignore[no-untyped-def]
    try:
        ZitadelJwt().verify(token, lambda kid: [key.public_key()], **options)
    except ZitadelAuthError as error:
        return str(error.code)
    return ""


def test_SignAndVerifyEveryAlgorithm() -> None:
    for algorithm in ("RS256", "PS256", "ES256", "ES384", "EdDSA"):
        signer = _signer(algorithm)
        token = ZitadelJwt().sign({"sub": "a"}, signer)
        claims = ZitadelJwt().verify(token, lambda kid: [signer.public_key()], require_expiry=False)
        assert claims["sub"] == "a", algorithm


def test_ParseRefusesBadTokens() -> None:
    key = _signer("ES256")
    for token in ("", "a", "a.b", "a.b.c", "!!.!!.!!", "a.b.c.d.e"):
        assert _refusal(token, key) == "token_invalid", token


def test_VerifyRefusesNoneAndCritical() -> None:
    key = _signer("ES256")
    none = f"{b64url(to_json({'alg': 'none'}))}.{b64url(to_json({'sub': 'a'}))}."
    critical = ZitadelJwt().sign({"sub": "a"}, key, {"crit": ["x"]})
    assert _refusal(none, key) == _refusal(critical, key) == "token_invalid"


def test_CheckTime() -> None:
    key = _signer("ES256")
    now = int(time.time())
    jwt = ZitadelJwt()
    assert _refusal(jwt.sign({"exp": now - 120}, key), key) == "token_expired"
    assert _refusal(jwt.sign({"exp": now - 30}, key), key) == ""
    for claims in ({}, {"exp": "1"}, {"exp": now + 60, "nbf": now + 120}):
        assert _refusal(jwt.sign(claims, key), key) == "token_invalid", claims


def test_Claims() -> None:
    key = _signer("ES256")
    token = ZitadelJwt().sign({"iss": "i", "aud": ["a"], "exp": time.time() + 60}, key)
    assert _refusal(token, key, issuer="i", audiences=["a"]) == ""
    assert _refusal(token, key, issuer="x") == "token_invalid"
    assert _refusal(token, key, audiences=["x"]) == "token_invalid"
    assert _refusal(token, key, types=["at+jwt"]) == "token_invalid"
    assert ZitadelJwt.peek(token)["iss"] == "i" and ZitadelJwt.looks_like(token)


def test_SignerRefusesWrongAlgorithm() -> None:
    pem = ed25519.Ed25519PrivateKey.generate().private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    )
    with pytest.raises(ZitadelAuthError):
        ZitadelPemSigner(pem.decode(), algorithm="RS256")


def test_KeyFileSigner() -> None:
    pem = rsa.generate_private_key(65537, 2048).private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.TraditionalOpenSSL,
        serialization.NoEncryption(),
    )
    content = json.dumps({"keyId": "7", "userId": "u", "key": pem.decode()})
    assert ZitadelKeyFileSigner(content).public_key().key_id == "7"
    with pytest.raises(ZitadelAuthError):
        ZitadelKeyFileSigner("{}")


def test_ThumbprintRFC7638Vector() -> None:
    jwk = {
        "kty": "RSA",
        "e": "AQAB",
        "n": "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tS"
        "oc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YG"
        "jQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-"
        "bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw",
    }
    found = ZitadelThumbprint.of(ZitadelPublicKey(jwk, "RS256"))
    assert found == "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs"


@pytest.mark.parametrize("depth", [65, 100_000])
def test_PeekRefusesDeepNesting(depth: int) -> None:
    claims = b64url('{"a":' + "[" * depth + "]" * depth + "}")
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        ZitadelJwt.peek(f"e30.{claims}.c2ln")
