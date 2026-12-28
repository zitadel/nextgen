from http.cookiejar import CookieJar
from urllib.parse import urlsplit

import fixture


def test_AUserWithoutASessionLogsIn() -> None:
    app = fixture.App()
    app.protect()
    status, _, body, url = app.get("/orders")
    assert (status, body, urlsplit(url).path) == (200, "ada", "/orders")


def test_ACallbackWorksOnceAndOnlyForTheBrowserThatStarted() -> None:
    app = fixture.App()
    app.protect()
    jar = CookieJar()
    location = "/orders"
    while "/auth/callback" not in location:
        location = app.send(location, jar=jar)[1]["location"]
    callback = location
    held = {"cookie": "; ".join(f"{c.name}={c.value}" for c in jar)}
    assert app.send(callback)[0] == 400, "another browser"
    assert app.send(callback, headers=held)[0] < 400, "first"
    assert app.send(callback, headers=held)[0] == 400, "second"
