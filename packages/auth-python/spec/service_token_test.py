from urllib.parse import urlsplit

import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.transport import Headers, Response


def _token_requests(app: fixture.App) -> int:
    return sum(1 for seen in app.fake.requests if urlsplit(seen.url).path == "/token")


def test_GetsATokenWithoutAUserAndCanRevokeIt() -> None:
    app = fixture.App()
    token = app.auth.tokens.service(resource=fixture.API).token()
    assert token.reveal()
    app.auth.tokens.revoke(token)


def test_ReusesTheTokenWhileItLasts() -> None:
    app = fixture.faked()
    app.auth.tokens.service().token()
    app.auth.tokens.service().token()
    assert _token_requests(app) == 1


def test_GetsANewTokenBeforeTheOldOneExpires() -> None:
    app = fixture.faked()
    app.auth.tokens.service().token()
    app.fake.clock.advance(280)
    app.auth.tokens.service().token()
    assert _token_requests(app) == 2


def test_FailsWhenTheServerCannotBeReached() -> None:
    app = fixture.faked()
    app.fake.answers["/token"] = lambda: Response(503)
    with pytest.raises(ZitadelAuthError) as raised:
        app.auth.tokens.service().token()
    assert raised.value.temporary


def test_PassesOnTheRefusalOfAClientThatProvesNothing() -> None:
    app = fixture.faked()
    app.fake.answers["/token"] = lambda: Response(
        401, Headers({"content-type": "application/json"}), b'{"error":"invalid_client"}'
    )
    with pytest.raises(ZitadelAuthError) as raised:
        app.auth.tokens.service().token()
    assert raised.value.server_error == "invalid_client"


def test_AJobWithARefusedCredentialGetsNoToken() -> None:
    faults = fixture.Faults()
    faults.refuse = True
    source = fixture.App(transport=faults).auth.tokens.service(resource=fixture.API)
    with pytest.raises(ZitadelAuthError) as raised:
        source.token()
    assert raised.value.code in ("server_refused", "renewal_refused")
