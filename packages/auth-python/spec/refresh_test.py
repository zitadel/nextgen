from concurrent.futures import ThreadPoolExecutor

import fixture

from zitadel_auth.port.transport import Headers, Response


def _expiring(**options: object) -> tuple[fixture.App, fixture.Faults]:
    """A login whose access token is due for a renewal."""
    faults = fixture.Faults()
    app = fixture.App("short", transport=faults, **options)
    app.protect()
    assert app.get("/orders")[2] == "ada"
    return app, faults


def _again(app: fixture.App) -> int:
    return app.send("/orders", headers={"cookie": app.cookies()})[0]


def _faked() -> fixture.App:
    """A login at the fake issuer, whose access token is not yet due."""
    app = fixture.faked()
    app.protect()
    assert app.get("/orders")[0] == 200
    return app


def _refused() -> Response:
    return Response(
        400, Headers({"content-type": "application/json"}), b'{"error":"invalid_grant"}'
    )


def _outage() -> Response:
    return Response(503)


def test_RenewsOnceForParallelRequests() -> None:
    app, faults = _expiring()
    faults.renewals = 0
    with ThreadPoolExecutor(5) as pool:
        assert set(pool.map(lambda _: _again(app), range(5))) == {200}
    assert faults.renewals == 1


def test_RenewsATokenThatIsDue() -> None:
    app = _faked()
    before = app.cookies()
    app.fake.clock.advance(280)
    assert app.get("/orders")[0] == 200
    assert app.cookies() != before


def test_KeepsATokenThatIsNotDue() -> None:
    app = _faked()
    before = app.cookies()
    app.get("/orders")
    assert app.cookies() == before


def test_KeepsTheSessionWhenTheServerCannotBeReached() -> None:
    app, faults = _expiring()
    faults.down = True
    assert _again(app) == 200
    faults.down = False
    assert app.get("/orders")[2] == "ada"


def test_Answers503DuringAnOutageAfterTheTokenExpired() -> None:
    app = _faked()
    app.fake.clock.advance(301)
    app.fake.answers["/token"] = _outage
    assert _again(app) == 503
    assert "session" in app.cookies()


def test_KeepsACookieSessionWhileItsRefusedTokenStillLasts() -> None:
    app, faults = _expiring()
    faults.refuse = True
    assert _again(app) == 200


def test_AsksToTryAgainInTheMinuteAfterARefusedTokenExpired() -> None:
    app = _faked()
    app.fake.clock.advance(301)
    app.fake.answers["/token"] = _refused
    assert _again(app) == 503


def test_EndsACookieSessionThatCannotBeRenewedAMinuteAfterItsTokenExpired() -> None:
    app = _faked()
    app.fake.clock.advance(400)
    app.fake.answers["/token"] = _refused
    assert _again(app) == 302
