from urllib.parse import parse_qsl, urlencode, urlsplit, urlunsplit

import fixture


def test_ARefusedLoginIsForbidden() -> None:
    app = fixture.App()
    app.protect()
    parts = urlsplit(app.callback())
    query = dict(parse_qsl(parts.query))
    del query["code"]
    query["error"] = "access_denied"
    callback = urlunsplit(parts._replace(query=urlencode(query)))
    assert app.send(callback, jar=app.jar)[0] == 403


def test_ARefusedCodeIsSentOnce() -> None:
    faults = fixture.Faults()
    app = fixture.App(transport=faults)
    app.protect()
    callback = app.callback()
    faults.refuse = True
    held = {"cookie": app.cookies()}
    assert app.send(callback, headers=held)[0] >= 400
    assert app.send(callback, headers=held)[0] == 400
