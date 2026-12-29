import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.jose.jose import ZitadelKeyFileSigner
from zitadel_auth.port.transport import Headers, Response


def test_GetsATokenWithASignedAssertion() -> None:
    source = fixture.App().auth.tokens.assertion(
        "robot", fixture.signer(), resource=fixture.API, scopes=[ZitadelScope("openid")]
    )
    assert source.token().reveal()


def test_PassesOnTheRefusalOfTheServer() -> None:
    app = fixture.faked()
    app.fake.answers["/token"] = lambda: Response(
        400, Headers({"content-type": "application/json"}), b'{"error":"invalid_grant"}'
    )
    with pytest.raises(ZitadelAuthError) as raised:
        app.auth.tokens.assertion("robot", fixture.signer()).token()
    assert raised.value.code == "server_refused"
    assert raised.value.server_error == "invalid_grant"


def test_RefusesAFileThatIsNotAKey() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelKeyFileSigner('{"type":"serviceaccount"}')
