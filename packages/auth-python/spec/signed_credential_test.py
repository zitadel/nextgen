import fixture
import pytest

from zitadel_auth.credential.credential import ZitadelSignedCredential
from zitadel_auth.failure.failure import ZitadelAuthError


def test_AJobProvesItselfWithASignedToken() -> None:
    credential = ZitadelSignedCredential(fixture.signer())
    source = fixture.App().auth.tokens.service(credential=credential, resource=fixture.API)
    assert source.token().reveal()


def test_ASignedProofThatTheServerRefusesGivesNoToken() -> None:
    faults = fixture.Faults()
    faults.refuse = True
    credential = ZitadelSignedCredential(fixture.signer())
    app = fixture.App(transport=faults)
    with pytest.raises(ZitadelAuthError) as raised:
        app.auth.tokens.service(credential=credential, resource=fixture.API).token()
    assert raised.value.code in ("server_refused", "renewal_refused")
