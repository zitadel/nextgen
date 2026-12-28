from concurrent.futures import ThreadPoolExecutor

import fixture


def _expiring(**options: object) -> tuple[fixture.App, fixture.Faults]:
    """A login whose access token is due for a renewal."""
    faults = fixture.Faults()
    app = fixture.App("short", transport=faults, **options)
    app.protect()
    assert app.get("/orders")[2] == "ada"
    return app, faults


def _again(app: fixture.App) -> int:
    return app.send("/orders", headers={"cookie": app.cookies()})[0]


def test_RequestsAtTheSameTimeRenewOnce() -> None:
    app, faults = _expiring()
    faults.renewals = 0
    with ThreadPoolExecutor(5) as pool:
        assert set(pool.map(lambda _: _again(app), range(5))) == {200}
    assert faults.renewals == 1


def test_ARefusedRenewalKeepsACookieSessionWhileItsTokenLasts() -> None:
    app, faults = _expiring()
    faults.refuse = True
    assert _again(app) == 200


def test_AServerOutageKeepsTheSession() -> None:
    app, faults = _expiring()
    faults.down = True
    assert _again(app) == 200
    faults.down = False
    assert app.get("/orders")[2] == "ada"
