import pytest
import vectors

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import ZitadelExpectation, ZitadelV4Dialect
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.jose.keyset import ZitadelKeySet
from zitadel_auth.port.port import create_services
from zitadel_auth.port.web import Request, Response
from zitadel_auth.resource.verifier import ZitadelLocalVerifier

_FILE = vectors.load("jwt")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_JWTVectors(case: dict) -> None:
    def transport(request: Request, timeout: float) -> Response:
        return vectors.json_response(_FILE["jwks"])

    clock = vectors.Clock(_FILE["now"])
    keys = ZitadelKeySet(
        f"{_FILE['issuer']}/keys", create_services(clock=clock, transport=transport)
    )
    verifier = ZitadelLocalVerifier(keys=lambda: keys, dialect=ZitadelV4Dialect(), clock=clock)
    want = ZitadelExpectation(_FILE["issuer"], (_FILE["audience"],))
    try:
        verifier.verify(ZitadelAccessToken(case["token"]), want)
        error = None
    except ZitadelAuthError as refused:
        error = str(refused.code)
    assert error == case["error"]
