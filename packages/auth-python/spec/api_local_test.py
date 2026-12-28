import fixture
import pytest

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError


def test_AnAPIRefusesTheTokenOfAnotherAPI() -> None:
    app = fixture.App()
    token = app.auth.tokens.service(resource=fixture.API).token()
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        app.auth.resource("https://billing.example.com").verify(token)


def test_AnAPIRefusesAChangedToken() -> None:
    app = fixture.App()
    token = app.auth.tokens.service(resource=fixture.API).token()
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        app.auth.resource(fixture.API).verify(ZitadelAccessToken(token.reveal() + "x"))
