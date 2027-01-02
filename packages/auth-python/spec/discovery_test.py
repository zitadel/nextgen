from urllib.parse import urlsplit

import fixture
import pytest

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.transport import Response

_DOCUMENT = "/.well-known/openid-configuration"


def test_FindsTheEndpointsOfTheServer() -> None:
    found = fixture.App().auth.metadata()
    assert found.token_endpoint == f"{fixture.SERVER}/zitadel/token"


def test_ReadsTheDocumentOnce() -> None:
    app = fixture.faked()
    app.auth.metadata()
    app.auth.metadata()
    assert sum(urlsplit(seen.url).path == _DOCUMENT for seen in app.fake.requests) == 1


def test_ReadsTheDocumentAgainAfterAnOutage() -> None:
    app = fixture.faked()
    app.fake.answers[_DOCUMENT] = lambda: Response(503)
    with pytest.raises(ZitadelAuthError) as raised:
        app.auth.metadata()
    assert raised.value.code == "server_unavailable"
    del app.fake.answers[_DOCUMENT]
    assert app.auth.metadata().token_endpoint


def test_FailsEarlyForAnAddressWithoutAServer() -> None:
    auth = ZitadelAuth(ZitadelAuthConfig(issuer="http://127.0.0.1:1", client_id="test-client"))
    with pytest.raises(ZitadelAuthError, match="server_unavailable"):
        auth.ready()
