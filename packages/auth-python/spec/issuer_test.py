from dataclasses import replace
from urllib.parse import parse_qsl, urlencode, urlsplit, urlunsplit

import pytest

import fixture

from zitadel_auth.failure.failure import ZitadelAuthError


def _with(address: str, **changes: str | None) -> str:
    parts = urlsplit(address)
    query = dict(parse_qsl(parts.query))
    query.update({k: v for k, v in changes.items() if v is not None})
    for name, value in changes.items():
        if value is None:
            query.pop(name, None)
    return urlunsplit(parts._replace(query=urlencode(query)))


def test_AnAnswerOfAnotherIssuerIsRefused() -> None:
    app = fixture.App()
    app.protect()
    callback = _with(app.callback(), iss="https://evil.example.com")
    assert app.send(callback, jar=app.jar)[0] == 400


def test_TheAnswerOfTheIssuerOfTheLoginIsAccepted() -> None:
    app = fixture.App()
    app.protect()
    callback = app.callback()
    assert app.send(callback, headers={"cookie": app.cookies()})[0] < 400


def test_AnAnswerWithoutTheIssuerOfAServerThatSendsItIsRefused() -> None:
    found = replace(
        fixture.App().auth.metadata(), authorization_response_iss_parameter_supported=True
    )
    app = fixture.App(server_metadata=found)
    app.protect()
    callback = _with(app.callback(), iss=None)
    assert app.send(callback, headers={"cookie": app.cookies()})[0] == 400


def test_IsAConfigurationErrorWhenItDiffersByATrailingSlash() -> None:
    app = fixture.App(f"{fixture.SERVER.replace('127.0.0.1', 'localhost')}/zitadel/")
    with pytest.raises(ZitadelAuthError) as error:
        app.auth.ready()
    assert error.value.code == "config_invalid"
