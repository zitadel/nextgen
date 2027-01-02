import threading
from urllib.parse import parse_qs, urlencode, urlsplit

import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.login.loopback import ZitadelLoopbackLogin


def test_FailsWhenNoBrowserOpens() -> None:
    app = fixture.App()

    def open_browser(address: str) -> None:
        raise RuntimeError("no browser")

    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelLoopbackLogin(app.auth.login).login(open_browser, timeout=10)
    assert raised.value.code == "login_refused"


def test_ReportsALoginThatTheServerRefused() -> None:
    app = fixture.App()

    def open_browser(address: str) -> None:
        asked = parse_qs(urlsplit(address).query)
        back = asked["redirect_uri"][0]
        query = urlencode({"error": "access_denied", "state": asked["state"][0]})
        threading.Thread(target=lambda: app.send(f"{back}?{query}")).start()

    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelLoopbackLogin(app.auth.login).login(open_browser, timeout=10)
    assert raised.value.code == "login_refused"
