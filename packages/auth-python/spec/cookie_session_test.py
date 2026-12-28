import time

import fixture

from zitadel_auth.testkit.fakes import ZitadelFixedClock


def test_AnExpiringTokenIsRenewed() -> None:
    app = fixture.App("short")
    app.protect()
    first = app.get("/orders")[1]["x-token"]
    _, headers, body, _ = app.get("/orders")
    assert body == "ada" and headers["x-token"] and headers["x-token"] != first


def test_AStoredSessionKeepsTheTokensOnTheServer() -> None:
    app = fixture.stored()
    app.protect()
    app.get("/orders")
    assert app.get("/orders")[2] == "ada"
    cookies = list(app.jar)
    assert len(cookies) == 1 and len(cookies[0].value or "") <= 200


def test_AChangedCookieIsNotASession() -> None:
    app = fixture.App()
    app.protect()
    app.get("/orders")
    changed = "; ".join(f"{c.name}=x{c.value}" for c in app.jar)
    assert app.send("/orders", headers={"cookie": changed})[0] == 302


def test_AnIdleSessionEnds() -> None:
    clock = ZitadelFixedClock(time.time())
    app = fixture.App(clock=clock)
    app.protect()
    app.get("/orders")
    clock.advance(48 * 3600)
    assert app.send("/orders", headers={"cookie": app.cookies()})[0] == 302
