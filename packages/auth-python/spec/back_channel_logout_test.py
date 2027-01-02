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


def test_RefusesAMessageThatWasChanged() -> None:
    app = fixture.stored()
    app.protect()
    assert app.get("/orders")[2] == "ada"
    assert _deliver(app, _logout_token() + "x") == 400
    assert app.send("/orders", jar=app.jar)[0] == 200


def test_RefusesAnAccessTokenAsAMessage() -> None:
    app = fixture.stored()
    access = app.auth.tokens.service(resource=fixture.API).token().reveal()
    assert _deliver(app, access) == 400


def test_RefusesAMessageThatWasReceivedBefore() -> None:
    app = fixture.stored()
    message = _logout_token()
    assert (_deliver(app, message), _deliver(app, message)) == (200, 400)


def test_IsNotServedWhenSessionsCannotBeFoundByUser() -> None:
    app = fixture.faked()
    assert _deliver(app, app.fake.logout_token(user_id="user-1")) == 404


def test_EndsTheStoredSession() -> None:
    app = fixture.stored()
    app.protect()
    assert app.get("/orders")[2] == "ada"
    assert _deliver(app, _logout_token()) == 200
    assert app.send("/orders", jar=app.jar)[0] == 302
