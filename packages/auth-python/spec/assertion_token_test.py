import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.jose.jose import ZitadelKeyFileSigner


def test_AMachineKeyGetsAToken() -> None:
    source = fixture.App().auth.tokens.assertion(
        "robot", fixture.signer(), resource=fixture.API, scopes=[ZitadelScope("openid")]
    )
    assert source.token().reveal()


def test_AFileThatIsNotAKeyIsRefused() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelKeyFileSigner('{"type":"serviceaccount"}')
