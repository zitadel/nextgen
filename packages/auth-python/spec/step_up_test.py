import time

import fixture

from zitadel_auth.authorize.authorize import ZitadelAssurance
from zitadel_auth.login.login import ZitadelLoginStartOptions
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.testkit.fakes import ZitadelFixedClock


def test_LetsAFreshEnoughLoginIn() -> None:
    app = fixture.App()
    app.protect("/safe", app.auth.guards.step_up(ZitadelAssurance(max_age_seconds=600)))
    assert app.get("/safe")[0] == 200


def test_SendsALoginThatIsTooOldToTheLoginPage() -> None:
    clock = ZitadelFixedClock(time.time())
    app = fixture.App(clock=clock)
    app.protect("/safe", app.auth.guards.step_up(ZitadelAssurance(max_age_seconds=60)))
    app.protect("/", app.auth.guards.login())
    app.get("/")
    clock.advance(180)
    _, headers, _, _ = app.send("/safe", jar=app.jar)
    assert "max_age=60" in headers["location"]


def test_AsksAnAPICallerForAStrongerLogin() -> None:
    app = fixture.App()
    resource = app.auth.resource(fixture.API)
    app.protect("/api", app.auth.guards.step_up(ZitadelAssurance(mfa=True), resource.guard()))
    token = app.auth.tokens.service(resource=fixture.API).token().reveal()
    _, headers, _, _ = app.send("/api", headers={"authorization": f"Bearer {token}"})
    assert "insufficient_user_authentication" in headers["www-authenticate"]


def test_RefusesAPasswordLoginWhereTwoFactorsAreAsked() -> None:
    app = fixture.App()
    app.protect("/safe", app.auth.guards.step_up(ZitadelAssurance(mfa=True)))
    assert app.get("/safe")[0] >= 400


def test_ARiskyActionAsksForAStrongerLogin() -> None:
    app = fixture.App()
    app.get("/auth/login")
    app.protect("/pay", app.auth.guards.step_up(ZitadelAssurance(mfa=True)))
    status, headers, _, _ = app.send("/pay", jar=app.jar)
    assert status == 302 and "acr_values=mfa" in headers["location"]


def test_RefusesAPasswordLoginWhereTwoFactorsAreAskedByTheLogin() -> None:
    app = fixture.App()

    def start(request: Request) -> Response:
        options = ZitadelLoginStartOptions(assurance=ZitadelAssurance(mfa=True))
        found = app.auth.login.start(options, request=request)
        headers = Headers([("set-cookie", cookie) for cookie in found.cookies])
        headers.set("location", found.location)
        return Response(302, headers)

    app.pages["/start"] = start
    assert app.get("/start")[0] >= 400
