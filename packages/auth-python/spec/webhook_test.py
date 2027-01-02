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


def test_AcceptsASignedCallOnce() -> None:
    verifier = _verifier(replay=ZitadelReplayGuard(ZitadelMemoryCache()))
    now = time.time()
    assert verifier.verify(_call(now)) == _BODY.encode()
    with pytest.raises(ZitadelAuthError) as raised:
        verifier.verify(_call(now))
    assert raised.value.code == "webhook_invalid"


def test_RefusesABodyThatWasChanged() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        _verifier().verify(_call(time.time(), _BODY + " "))
    assert raised.value.code == "webhook_invalid"


def test_RefusesAnOldCall() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        _verifier().verify(_call(time.time() - 3600))
    assert raised.value.code == "webhook_invalid"


def test_RefusesACallWithoutASignature() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        _verifier().verify(_call(None))
    assert raised.value.code == "webhook_invalid"
