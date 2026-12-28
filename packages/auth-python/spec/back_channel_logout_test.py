import json
import urllib.request
from urllib.parse import urlencode

import fixture


def _logout_token() -> str:
    form = {
        "grant_type": "client_credentials",
        "scope": "logout",
        "client_id": "test-client",
        "client_secret": "test-client-secret",
    }
    url = f"{fixture.SERVER}/zitadel/token"
    with urllib.request.urlopen(url, urlencode(form).encode()) as answer:
        return str(json.load(answer)["access_token"])


def _deliver(app: fixture.App, message: str) -> int:
    return app.send(
        "/auth/backchannel-logout",
        "POST",
        {"content-type": "application/x-www-form-urlencoded"},
        body=urlencode({"logout_token": message}).encode(),
    )[0]


def test_ALogoutMessageThatWasChangedOrIsNoLogoutMessageIsRefused() -> None:
    app = fixture.stored()
    access = app.auth.tokens.service(resource=fixture.API).token().reveal()
    for message in (_logout_token() + "x", access):
        assert _deliver(app, message) == 400


def test_ALogoutMessageIsAcceptedOnce() -> None:
    app = fixture.stored()
    message = _logout_token()
    assert (_deliver(app, message), _deliver(app, message)) == (200, 400)


def test_ALogoutMessageEndsTheStoredSession() -> None:
    app = fixture.stored()
    app.protect()
    assert app.get("/orders")[2] == "ada"
    assert _deliver(app, _logout_token()) == 200
    assert app.send("/orders", jar=app.jar)[0] == 302
