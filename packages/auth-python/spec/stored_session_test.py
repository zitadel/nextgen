import fixture


def test_IsGoneAfterLogoutEvenWithTheOldCookie() -> None:
    app = fixture.stored()
    app.protect()
    app.get("/orders")
    cookie = app.cookies()
    app.send("/auth/logout", "POST", jar=app.jar)
    assert app.send("/orders", headers={"cookie": cookie})[0] == 302


def test_ForgetsASessionThatTheStoreNoLongerHolds() -> None:
    app = fixture.stored()
    app.protect()
    app.get("/orders")
    cookie = app.cookies()
    other = fixture.stored()
    other.protect()
    assert other.send("/orders", headers={"cookie": cookie})[0] == 302
