import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError


def test_AJobGetsATokenWithoutAUser() -> None:
    app = fixture.App()
    token = app.auth.tokens.service(resource=fixture.API).token()
    assert token.reveal()
    app.auth.tokens.revoke(token)


def test_AJobWithARefusedCredentialGetsNoToken() -> None:
    faults = fixture.Faults()
    faults.refuse = True
    source = fixture.App(transport=faults).auth.tokens.service(resource=fixture.API)
    with pytest.raises(ZitadelAuthError) as raised:
        source.token()
    assert raised.value.code in ("server_refused", "renewal_refused")
