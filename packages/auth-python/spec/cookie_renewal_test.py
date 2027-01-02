import fixture

from zitadel_auth.testkit.fakes import ZitadelFixedClock


def test_WritesTheRenewedTokensBackToTheCookie() -> None:
    app = fixture.App("short")
    app.protect()
    app.get("/orders")
    before = app.cookies()
    status, headers, body, _ = app.get("/orders")
    assert (status, body) == (200, "ada") and headers.get_all("set-cookie")
    assert app.cookies() != before


def test_TheUserStaysLoggedInAfterTheAccessTokenExpired() -> None:
    import time

    clock = ZitadelFixedClock(time.time())
    app = fixture.App("short", clock=clock)
    app.protect()
    app.get("/orders")
    clock.advance(25)
    assert app.get("/orders")[2] == "ada"
