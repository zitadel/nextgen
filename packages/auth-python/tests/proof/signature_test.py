import pytest
import vectors

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.jose.jose import ZitadelPublicKey
from zitadel_auth.port.web import Headers, Request
from zitadel_auth.proof.signature import ZitadelHttpSignatureChecker

_FILE = vectors.load("http_signature")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_SignatureVectors(case: dict) -> None:
    keys = [
        ZitadelPublicKey(jwk=k, algorithm=k.get("alg"), key_id=k.get("kid"))
        for k in _FILE["jwks"]["keys"]
    ]
    checker = ZitadelHttpSignatureChecker(
        keys, clock=vectors.Clock(_FILE["now"]), max_age_seconds=_FILE["maxAgeSeconds"]
    )
    request = Request(
        case["url"],
        case["method"],
        Headers(case["headers"]),
        (case.get("body") or "").encode(),
    )
    try:
        checker.check(request, {})
        passed = True
    except ZitadelAuthError:
        passed = False
    assert passed == case["valid"]
