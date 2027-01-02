import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import wrap
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.proof.signature import ZitadelHttpSignatureChecker, ZitadelHttpSignatureSender

_URL = "https://orders.example.com/x"


def test_NeedsTheSignatureWhenTheAPIChecksIt() -> None:
    key = fixture.signer()
    app = fixture.App()
    resource = app.auth.resource(
        fixture.API,
        callers=("user", "service"),
        proofs=[ZitadelHttpSignatureChecker([key.public_key()])],
    )
    app.pages["/api"] = wrap(resource.guard(), lambda request, context: Response(200))
    token = app.auth.tokens.service(resource=fixture.API).token()
    assert app.send("/api", headers={"authorization": f"Bearer {token.reveal()}"})[0] == 401
    plain = Request(
        f"{fixture.API}/api", headers=Headers({"authorization": f"Bearer {token.reveal()}"})
    )
    signed = ZitadelHttpSignatureSender(key).prove(plain, token, None)
    assert app.send("/api", headers=dict(signed.headers))[0] == 200


def test_RefusesARequestWhoseBodyWasChanged() -> None:
    key = fixture.signer()
    checker = ZitadelHttpSignatureChecker(
        [key.public_key()], replay=ZitadelReplayGuard(ZitadelMemoryCache())
    )
    signed = ZitadelHttpSignatureSender(key).prove(Request(_URL, "POST", body=b"{}"), None)
    signed.body = b"[]"
    with pytest.raises(ZitadelAuthError):
        checker.check(signed, {})


def test_RefusesARequestThatWasSentBefore() -> None:
    key = fixture.signer()
    checker = ZitadelHttpSignatureChecker(
        [key.public_key()], replay=ZitadelReplayGuard(ZitadelMemoryCache())
    )
    signed = ZitadelHttpSignatureSender(key).prove(Request(_URL), None)
    checker.check(signed, {})
    with pytest.raises(ZitadelAuthError, match="proof_repeated"):
        checker.check(signed, {})


def test_ARequestWithoutAValidSignatureIsRefused() -> None:
    key = fixture.signer()
    checker = ZitadelHttpSignatureChecker([key.public_key()])
    with pytest.raises(ZitadelAuthError):
        checker.check(Request(_URL), {})
    signed = ZitadelHttpSignatureSender(key).prove(Request(_URL), None)
    signed.method = "DELETE"
    with pytest.raises(ZitadelAuthError):
        checker.check(signed, {})
