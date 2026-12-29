import fixture
import pytest

from zitadel_auth.credential.credential import ZitadelSignedCredential
from zitadel_auth.failure.failure import ZitadelAuthError


def test_GetsATokenWithoutAClientSecret() -> None:
    credential = ZitadelSignedCredential(fixture.signer())
    app = fixture.App(credential=credential, config_changes={"client_secret": None})
    assert app.auth.tokens.service().token().reveal()


def test_AJobProvesItselfWithASignedToken() -> None:
    credential = ZitadelSignedCredential(fixture.signer())
    source = fixture.App().auth.tokens.service(credential=credential, resource=fixture.API)
    assert source.token().reveal()


def test_PassesOnTheRefusalOfTheServer() -> None:
    faults = fixture.Faults("invalid_client")
    faults.refuse = True
    credential = ZitadelSignedCredential(fixture.signer())
    app = fixture.App(transport=faults)
    with pytest.raises(ZitadelAuthError) as raised:
        app.auth.tokens.service(credential=credential, resource=fixture.API).token()
    assert raised.value.code in ("server_refused", "renewal_refused")
    assert raised.value.server_error == "invalid_client"
