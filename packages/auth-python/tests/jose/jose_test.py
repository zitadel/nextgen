import pytest
import vectors

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.jose.jose import (
    ZitadelJwt,
    ZitadelPemDecrypter,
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
