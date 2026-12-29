import time

import fixture

from zitadel_auth.testkit.fakes import ZitadelFixedClock


def test_RenewsAnExpiringToken() -> None:
    app = fixture.App("short")
    app.protect()
    first = app.get("/orders")[1]["x-token"]
    _, headers, body, _ = app.get("/orders")
    assert body == "ada" and headers["x-token"] and headers["x-token"] != first


def test_KeepsTheTokensOfAStoredSessionOnTheServer() -> None:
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


def test_EndsAfterTheIdleLimit() -> None:
    app = fixture.faked()
    app.protect()
    app.get("/orders")
    app.fake.clock.advance(3601)
    assert app.send("/orders", jar=app.jar)[0] == 302


def test_EndsAfterItsMaximumLifeAlthoughItWasUsed() -> None:
    app = fixture.faked()
    app.protect()
    app.get("/orders")
    for _ in range(3):
        app.fake.clock.advance(3000)
        app.send("/orders", jar=app.jar)
    assert app.send("/orders", jar=app.jar)[0] == 302
    assert not any("session" in cookie.name for cookie in app.jar)


def test_AnIdleSessionEnds() -> None:
    clock = ZitadelFixedClock(time.time())
    app = fixture.App(clock=clock)
    app.protect()
    app.get("/orders")
    clock.advance(48 * 3600)
    assert app.send("/orders", headers={"cookie": app.cookies()})[0] == 302
