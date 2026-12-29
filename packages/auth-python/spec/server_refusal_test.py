from urllib.parse import parse_qsl, urlencode, urlsplit, urlunsplit

import fixture

from zitadel_auth.port.transport import Headers, Response


def _refused() -> Response:
    return Response(400, Headers({"content-type": "application/json"}), b'{"error":"invalid_grant"}')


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


def test_DoesNotLogTheUserIn() -> None:
    app = fixture.faked()
    app.fake.answers["/token"] = _refused
    app.protect()
    assert app.get("/orders")[0] >= 400
    assert "session" not in ",".join(cookie.name for cookie in app.jar)
