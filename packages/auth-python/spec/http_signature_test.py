import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.transport import Request
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.proof.signature import ZitadelHttpSignatureChecker, ZitadelHttpSignatureSender

_URL = "https://orders.example.com/x"


def test_ASignedRequestIsAcceptedOnce() -> None:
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
