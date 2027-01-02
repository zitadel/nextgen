import fixture


def test_EndsTheSessionInTheApplicationAndAtTheServer() -> None:
    app = fixture.App()
    app.protect()
    app.get("/orders")
    status, headers, _, _ = app.send("/auth/logout", "POST", jar=app.jar)
    assert headers["location"].startswith(f"{fixture.SERVER}/zitadel/endsession?"), status
    assert app.send("/orders", jar=app.jar)[0] == 302


def test_RefusesALogoutByALink() -> None:
    app = fixture.App()
    app.protect()
    app.get("/orders")
    assert app.send("/auth/logout", headers={"cookie": app.cookies()})[0] >= 400
    assert app.get("/orders")[2] == "ada"


def test_RefusesAnAnswerThatNoLogoutOfTheBrowserStarted() -> None:
    app = fixture.App()
    app.protect()
    app.get("/orders")
    path = "/auth/logout/callback?state=unknown"
    assert app.send(path, headers={"cookie": app.cookies()})[0] >= 400
    assert app.get("/orders")[2] == "ada"
