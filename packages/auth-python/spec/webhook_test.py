import hashlib
import hmac
import time

import pytest

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.port import ZitadelMemoryCache, create_services
from zitadel_auth.port.transport import Headers, Request
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.webhook.webhook import ZitadelWebhookOptions, ZitadelWebhookVerifier

_KEY = "0123456789abcdef0123456789abcdef"
_BODY = '{"event":"user.added"}'


def _call(at: float | None, sent: str = _BODY) -> Request:
    headers = Headers()
    if at is not None:
        mac = hmac.new(_KEY.encode(), f"{int(at)}.{_BODY}".encode(), hashlib.sha256).hexdigest()
        headers.set("zitadel-signature", f"t={int(at)},v1={mac}")
    return Request("https://app.example.com/hook", "POST", headers, sent.encode())


def _verifier(**options: object) -> ZitadelWebhookVerifier:
    return ZitadelWebhookVerifier(
        ZitadelSecret(_KEY),
        create_services(),
        ZitadelWebhookOptions(**options),  # type: ignore[arg-type]
    )


def test_ASignedCallOfTheServerIsAccepted() -> None:
    assert _verifier().verify(_call(time.time())) == _BODY.encode()


def test_ACallThatIsUnsignedOldChangedOrRepeatedIsRefused() -> None:
    verifier = _verifier(replay=ZitadelReplayGuard(ZitadelMemoryCache()))
    now = time.time()
    for bad in (_call(None), _call(now - 3600), _call(now, _BODY + " ")):
        with pytest.raises(ZitadelAuthError):
            verifier.verify(bad)
    verifier.verify(_call(now))
    with pytest.raises(ZitadelAuthError):
        verifier.verify(_call(now))
