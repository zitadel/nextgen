import threading
import urllib.request

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.login.loopback import ZitadelLoopbackLogin
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.web import Request
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer


def test_LoopbackLogin() -> None:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))

    def open_browser(address: str) -> None:
        back = issuer(Request(address)).headers.get("location") or ""
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        threading.Thread(target=lambda: opener.open(back, timeout=5).read()).start()

    tokens = ZitadelLoopbackLogin(auth.login).login(open_browser, timeout=10)
    assert tokens.refresh_token is not None
