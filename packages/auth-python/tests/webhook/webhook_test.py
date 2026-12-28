import hashlib
import hmac
from typing import Any

import pytest
import vectors

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.port.port import ZitadelMemoryCache, create_services
from zitadel_auth.port.web import Headers, Request
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.testkit.issuer import fake_signer
from zitadel_auth.webhook.webhook import ZitadelWebhookOptions, ZitadelWebhookVerifier

_FILE = vectors.load("webhook")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_WebhookVectors(case: dict) -> None:
    verifier = ZitadelWebhookVerifier(
        ZitadelSecret(_FILE["secret"]),
        create_services(clock=vectors.Clock(_FILE["now"])),
        ZitadelWebhookOptions(tolerance_seconds=_FILE["toleranceSeconds"]),
    )
    request = Request(
        "https://app.example.com/hook",
        "POST",
        Headers({"zitadel-signature": case["header"]}),
        case["body"].encode(),
    )
    try:
        verifier.verify(request)
        passed = True
    except ZitadelAuthError:
        passed = False
    assert passed == case["valid"]


_NOW = 1000


def _call(key: str, body: str, at: int = _NOW) -> Request:
    mac = hmac.new(key.encode(), f"{at}.{body}".encode(), hashlib.sha256).hexdigest()
    headers = Headers({"zitadel-signature": f"t={at},v1=00,v1={mac}"})
    return Request("https://app.example.com/hook", "POST", headers, body.encode())


def _verifier(clock: vectors.Clock, **options: Any) -> ZitadelWebhookVerifier:
    return ZitadelWebhookVerifier(
        ZitadelSecret("signing"), create_services(clock=clock), ZitadelWebhookOptions(**options)
    )


def _replay(clock: vectors.Clock) -> ZitadelReplayGuard:
    return ZitadelReplayGuard(ZitadelMemoryCache(max_entries=10, clock=clock))


def _refused(verifier: ZitadelWebhookVerifier, request: Request) -> bool:
    try:
        verifier.verify(request)
    except ZitadelAuthError as error:
        assert error.code == "webhook_invalid"
        return True
    return False


def test_Verify() -> None:
    clock = vectors.Clock(_NOW)
    verifier = _verifier(clock, body_limit=20, replay=_replay(clock))
    good = _call("signing", '{"a":1}')
    assert verifier.verify(good) == b'{"a":1}' and good.body == b'{"a":1}'
    tampered = _call("signing", '{"a":2}')
    tampered.body = b'{"a":3}'
    missing = _call("signing", "{}")
    missing.headers.delete("zitadel-signature")
    for request in (
        _call("signing", '{"a":1}'),
        _call("other", "{}"),
        _call("signing", "{}", _NOW - 3600),
        tampered,
        missing,
        _call("signing", '{"a":"' + "x" * 30 + '"}'),
        _call("signing", "nonsense"),
    ):
        assert _refused(verifier, request)
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelWebhookVerifier(ZitadelSecret(""), create_services(clock=clock))


def test_AChangedHeaderIsStillAReplay() -> None:
    clock = vectors.Clock(_NOW)
    verifier = _verifier(clock, replay=_replay(clock))
    verifier.verify(_call("signing", "{}"))
    again = _call("signing", "{}")
    again.headers.set("zitadel-signature", again.headers["zitadel-signature"] + ",v1=ff")
    assert _refused(verifier, again)


class _Opens:
    def __init__(self, inner: str) -> None:
        self._inner = inner

    def decrypt(self, token: str) -> str:
        if token != "a.b.c.d.e":
            raise ZitadelAuthError("webhook_invalid")
        return self._inner


def test_EncryptedBody() -> None:
    clock = vectors.Clock(_NOW)
    signer = fake_signer("k")
    inner = ZitadelJwt(clock=clock).sign({"user": "ada"}, signer, {})

    def keys(kid: str | None) -> list[Any]:
        return [signer.public_key()]

    for held, body, ok in (
        (inner, "a.b.c.d.e", True),
        (inner, '{"user":"ada"}', False),
        (inner, "x.y.z.w.v", False),
        ('{"user":"ada"}', "a.b.c.d.e", False),
        (inner[:-4] + "AAAA", "a.b.c.d.e", False),
    ):
        verifier = _verifier(clock, decrypter=_Opens(held), keys=keys)
        request = _call("signing", body)
        if ok:
            assert verifier.verify(request) == b'{"user":"ada"}'
        else:
            assert _refused(verifier, request)
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        _verifier(clock, decrypter=_Opens(""))


def test_AReplayAtTheLastMomentIsRefused() -> None:
    clock = vectors.Clock(_NOW)
    verifier = _verifier(clock, tolerance_seconds=60, replay=_replay(clock))
    verifier.verify(_call("signing", "{}", _NOW + 60))
    clock.time = _NOW + 120
    assert _refused(verifier, _call("signing", "{}", _NOW + 60))
