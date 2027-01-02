import threading
import urllib.request

import pytest
from helpers import world

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.login.loopback import ZitadelLoopbackLogin
from zitadel_auth.port.transport import Request


def test_Loopback() -> None:
    issuer, auth = world()

    def open_browser(address: str) -> None:
        back = issuer(Request(address)).headers.get("location") or ""
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        threading.Thread(target=lambda: opener.open(back, timeout=5).read()).start()

    loopback = ZitadelLoopbackLogin(auth.login)
    assert loopback.login(open_browser, timeout=10).refresh_token is not None
    with pytest.raises(ZitadelAuthError, match="try_again"):
        loopback.login(lambda address: None, timeout=0.01)


def test_LoginIsRefusedWhenTheBrowserCannotBeOpened() -> None:
    _, auth = world()

    def open_browser(address: str) -> None:
        raise RuntimeError("no browser")

    loopback = ZitadelLoopbackLogin(auth.login)
    with pytest.raises(ZitadelAuthError, match="login_refused"):
        loopback.login(open_browser, timeout=0.01)
