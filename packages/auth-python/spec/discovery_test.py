import fixture
import pytest

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.failure.failure import ZitadelAuthError


def test_TheServerIsDiscovered() -> None:
    found = fixture.App().auth.metadata()
    assert found.token_endpoint == f"{fixture.SERVER}/zitadel/token"


def test_AServerThatDoesNotAnswerIsNotReady() -> None:
    auth = ZitadelAuth(ZitadelAuthConfig(issuer="http://127.0.0.1:1", client_id="test-client"))
    with pytest.raises(ZitadelAuthError, match="server_unavailable"):
        auth.ready()
