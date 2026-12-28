import fixture

from zitadel_auth.authorize.authorize import ZitadelAssurance
from zitadel_auth.login.login import ZitadelLoginStartOptions
from zitadel_auth.port.web import Request, Response


def test_ARiskyActionAsksForAStrongerLogin() -> None:
    app = fixture.App()
    app.get("/auth/login")
    app.protect("/pay", app.auth.guards.step_up(ZitadelAssurance(mfa=True)))
    status, headers, _, _ = app.send("/pay", jar=app.jar)
    assert status == 302 and "acr_values=mfa" in headers["location"]


def test_ALoginThatIsWeakerThanAskedIsRefused() -> None:
    app = fixture.App()

    def start(request: Request) -> Response:
        options = ZitadelLoginStartOptions(assurance=ZitadelAssurance(mfa=True))
        return app.auth.login.start(options, request=request).to_response()

    app.pages["/start"] = start
    assert app.get("/start")[0] >= 400
