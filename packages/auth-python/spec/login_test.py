import threading
from http.cookiejar import CookieJar
from urllib.parse import parse_qs, parse_qsl, urlencode, urlsplit, urlunsplit

import fixture

from zitadel_auth.login.loopback import ZitadelLoopbackLogin


def _callback(app: fixture.App, jar: CookieJar) -> str:
    location = "/orders"
    while "/auth/callback" not in location:
        location = app.send(location, jar=jar)[1]["location"]
    return location


def test_LogsAUserWithoutASessionIn() -> None:
    app = fixture.App()
    app.protect()
    status, _, body, url = app.get("/orders")
    assert (status, body, urlsplit(url).path) == (200, "ada", "/orders")


def test_LogsACommandLineToolIn() -> None:
    app = fixture.App()

    def open_browser(address: str) -> None:
        threading.Thread(target=lambda: app.get(address)).start()

    tokens = ZitadelLoopbackLogin(app.auth.login).login(open_browser, timeout=10)
    assert tokens.access_token.reveal()
    assert tokens.id_token is not None


def test_SendsTheBrowserToTheLoginServerWithPKCE() -> None:
    app = fixture.faked()
    app.protect()
    _, headers, _, _ = app.send("/orders")
    assert parse_qs(urlsplit(headers["location"]).query)["code_challenge_method"] == ["S256"]


def test_RefusesACallbackThatNoLoginOfTheBrowserStarted() -> None:
    app = fixture.App()
    app.protect()
    callback = _callback(app, CookieJar())
    assert app.send(callback)[0] == 400


def test_RefusesACallbackThatWasUsedBefore() -> None:
    app = fixture.App()
    app.protect()
    jar = CookieJar()
    callback = _callback(app, jar)
    held = {"cookie": "; ".join(f"{c.name}={c.value}" for c in jar)}
    assert app.send(callback, headers=held)[0] < 400
    assert app.send(callback, headers=held)[0] == 400


def test_NeverReturnsToAnotherSite() -> None:
    app = fixture.App()
    _, _, _, url = app.get("/auth/login?return_to=https://evil.example.com/")
    parts = urlsplit(url)
    assert f"{parts.scheme}://{parts.netloc}" == app.url


def test_RefusesALoginThatTheLoginServerRefused() -> None:
    app = fixture.App()
    app.protect()
    parts = urlsplit(app.callback())
    query = dict(parse_qsl(parts.query))
    del query["code"]
    query["error"] = "access_denied"
    callback = urlunsplit(parts._replace(query=urlencode(query)))
    assert app.send(callback, jar=app.jar)[0] == 403


def test_RefusesACookieThatWasChanged() -> None:
    app = fixture.App()
    app.protect()
    app.get("/orders")
    changed = "; ".join(f"{c.name}=x{c.value}" for c in app.jar)
    assert app.send("/orders", headers={"cookie": changed})[0] == 302
