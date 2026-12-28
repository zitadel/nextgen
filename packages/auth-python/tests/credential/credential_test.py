import base64

from zitadel_auth.credential.credential import (
    ZitadelPublicCredential,
    ZitadelSecretCredential,
    ZitadelSignedCredential,
    ZitadelTokenRequest,
)
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.testkit.issuer import fake_signer

_REQUEST = ZitadelTokenRequest("https://id.example.com/token", {}, {"grant_type": "x"},
                               "https://id.example.com")


def test_PublicCredential() -> None:
    out = ZitadelPublicCredential("app").authenticate(_REQUEST)
    assert out.value("client_id") == "app" and not out.headers


def test_SecretCredential() -> None:
    secret = ZitadelSecret("s e:c")
    header = ZitadelSecretCredential("app", secret).authenticate(_REQUEST)
    scheme, value = header.headers["authorization"].split()
    assert scheme == "Basic" and base64.b64decode(value) == b"app:s+e%3Ac"
    assert header.value("client_secret") is None
    body = ZitadelSecretCredential("app", secret, "body").authenticate(_REQUEST)
    assert body.value("client_secret") == "s e:c" and not body.headers


def test_SignedCredential() -> None:
    signer = fake_signer()
    out = ZitadelSignedCredential(signer, client_id="app").authenticate(_REQUEST)
    claims = ZitadelJwt().verify(out.value("client_assertion") or "",
                                 lambda kid: [signer.public_key()])
    assert claims["iss"] == claims["sub"] == "app" and claims["jti"]
