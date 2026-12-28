import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError


def test_AJobRevokesItsToken() -> None:
    app = fixture.App()
    app.auth.tokens.revoke(app.auth.tokens.service(resource=fixture.API).token())


def test_ATokenThatCannotBeRevokedIsReported() -> None:
    faults = fixture.Faults()
    app = fixture.App(transport=faults)
    token = app.auth.tokens.service(resource=fixture.API).token()
    faults.down = True
    with pytest.raises(ZitadelAuthError, match="server_unavailable"):
        app.auth.tokens.revoke(token)
