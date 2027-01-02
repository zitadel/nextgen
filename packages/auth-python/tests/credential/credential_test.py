import base64

import pytest

from zitadel_auth.credential.credential import (
    ZitadelPublicCredential,
    ZitadelSecretCredential,
    ZitadelSignedCredential,
    ZitadelTokenRequest,
)
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.testkit.issuer import fake_signer

_REQUEST = ZitadelTokenRequest(
    "https://id.example.com/token", {}, {"grant_type": "x"}, "https://id.example.com"
)


def test_AddsOnlyTheClientIDWithoutASecret() -> None:
    out = ZitadelPublicCredential("app").authenticate(_REQUEST)
    assert out.value("client_id") == "app" and not out.headers
    assert _REQUEST.value("client_id") is None


def test_FormEncodesTheBasicHeader() -> None:
    header = ZitadelSecretCredential("app", ZitadelSecret("s e:c")).authenticate(_REQUEST)
    scheme, value = header.headers["authorization"].split()
    assert scheme == "Basic" and base64.b64decode(value) == b"app:s+e%3Ac"


def test_PutsTheSecretIntoTheBodyOnRequest() -> None:
    body = ZitadelSecretCredential("app", ZitadelSecret("s e:c"), "body").authenticate(_REQUEST)
    assert body.value("client_secret") == "s e:c" and not body.headers


def test_SendsNoSecretInTheBodyByDefault() -> None:
    header = ZitadelSecretCredential("app", ZitadelSecret("s e:c")).authenticate(_REQUEST)
    assert header.value("client_secret") is None


def test_SignsAnAssertionForTheServer() -> None:
    signer = fake_signer()
    request = ZitadelTokenRequest("https://a.example/token")
    assertion = ZitadelSignedCredential(signer, client_id="app").authenticate(request)
    claims = ZitadelJwt().verify(
        assertion.value("client_assertion") or "", lambda kid: [signer.public_key()]
    )
    assert (claims["iss"], claims["sub"], claims["aud"]) == ("app", "app", "https://a.example")


def test_UsesTheClientIDAndTheIssuerOfTheRequest() -> None:
    signer = fake_signer()
    request = ZitadelTokenRequest(
        "https://issuer.example.com/oauth/token",
        {},
        {},
        "https://issuer.example.com/tenant",
        "app",
    )
    assertion = ZitadelSignedCredential(signer).authenticate(request).value("client_assertion")
    claims = ZitadelJwt().verify(
        assertion or "",
        lambda kid: [signer.public_key()],
        types=["client-authentication+jwt"],
        audiences=["https://issuer.example.com/tenant"],
    )
    assert claims["sub"] == "app" and claims["iss"] == "app"


def test_IsRefusedWithoutAnyClientID() -> None:
    request = ZitadelTokenRequest("https://a.example")
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelSignedCredential(fake_signer()).authenticate(request)
    assert raised.value.code == "config_invalid" and raised.value.setting == "clientId"


def test_TheAssertionVerifies() -> None:
    signer = fake_signer()
    out = ZitadelSignedCredential(signer, client_id="app").authenticate(_REQUEST)
    claims = ZitadelJwt().verify(
        out.value("client_assertion") or "", lambda kid: [signer.public_key()]
    )
    assert claims["iss"] == claims["sub"] == "app" and claims["jti"]
