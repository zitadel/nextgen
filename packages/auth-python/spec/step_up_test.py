import fixture

from zitadel_auth.authorize.authorize import ZitadelAssurance
from zitadel_auth.login.login import ZitadelLoginStartOptions
from zitadel_auth.port.transport import Headers, Request, Response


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
        found = app.auth.login.start(options, request=request)
        headers = Headers([("set-cookie", cookie) for cookie in found.cookies])
        headers.set("location", found.location)
        return Response(302, headers)

    app.pages["/start"] = start
    assert app.get("/start")[0] >= 400
