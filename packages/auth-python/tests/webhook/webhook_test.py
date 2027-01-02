import hashlib
import hmac
from typing import Any

import pytest
from helpers import Clock, code_of

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.port.port import ZitadelMemoryCache, create_services
from zitadel_auth.port.transport import Headers, Request
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.testkit.issuer import fake_signer
from zitadel_auth.webhook.webhook import ZitadelWebhookOptions, ZitadelWebhookVerifier

_FILE = {
    "cases": [
        {
            "name": "valid",
            "header": "t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
            "body": '{"event":"user.created"}',
            "valid": True,
        },
        {
            "name": "second signature matches",
            "header": "t=1800000000,v1=00,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
            "body": '{"event":"user.created"}',
            "valid": True,
        },
        {
            "name": "changed body",
            "header": "t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
            "body": '{"event":"user.created"} ',
            "valid": False,
        },
        {
            "name": "old",
            "header": "t=1799999699,v1=579a357686e0a21dc7339e2f8b8c90a405127fda915de0b72ef6202b51ca2aea",
            "body": '{"event":"user.created"}',
            "valid": False,
        },
        {
            "name": "future",
            "header": "t=1800000301,v1=0309d909d848bec6902b7135f2372c751e5dbecc5e3a971fc27a8f6143dbbc67",
            "body": '{"event":"user.created"}',
            "valid": False,
        },
        {
            "name": "no time",
            "header": "v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
            "body": '{"event":"user.created"}',
            "valid": False,
        },
        {
            "name": "no signature",
            "header": "t=1800000000",
            "body": '{"event":"user.created"}',
            "valid": False,
        },
        {
            "name": "not JSON",
            "header": "t=1800000000,v1=adc4ba224346f38053231b23e084113196a32df10ad1bca69b8a664b1b2aeae5",
            "body": "x",
            "valid": False,
        },
    ],
    "headerName": "ZITADEL-Signature",
    "now": 1800000000,
    "secret": "0123456789abcdef0123456789abcdef",
    "toleranceSeconds": 300,
}


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_WebhookVectors(case: dict) -> None:
    verifier = ZitadelWebhookVerifier(
        ZitadelSecret(_FILE["secret"]),
        create_services(clock=Clock(_FILE["now"])),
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


def _verifier(clock: Clock, **options: Any) -> ZitadelWebhookVerifier:
    return ZitadelWebhookVerifier(
        ZitadelSecret("signing"), create_services(clock=clock), ZitadelWebhookOptions(**options)
    )


def _replay(clock: Clock) -> ZitadelReplayGuard:
    return ZitadelReplayGuard(ZitadelMemoryCache(max_entries=10, clock=clock))


def _refused(verifier: ZitadelWebhookVerifier, request: Request) -> bool:
    try:
        verifier.verify(request)
    except ZitadelAuthError as error:
        assert error.code == "webhook_invalid"
        return True
    return False


def test_ReturnsTheSignedBody() -> None:
    clock = Clock(_NOW)
    verifier = _verifier(clock, replay=_replay(clock))
    good = _call("signing", '{"a":1}')
    assert verifier.verify(good) == b'{"a":1}' and good.body == b'{"a":1}'


def test_IsRefused() -> None:
    clock = Clock(1000)
    verifier = ZitadelWebhookVerifier(ZitadelSecret("k" * 32), create_services(clock=clock))
    mac = hmac.new(("k" * 32).encode(), b"1000.plain", hashlib.sha256).hexdigest()
    request = Request(
        "https://app.example.com/hook",
        "POST",
        Headers({"zitadel-signature": f"t=1000,v1={mac}"}),
        b"plain",
    )
    assert _refused(verifier, request)


@pytest.mark.parametrize(
    ("name", "body", "signed", "age"),
    [
        ("changed", "b", "a", 0),
        ("old", "a", "a", 301),
        ("from the future", "a", "a", -301),
        ("too large", "a" * 21, "a" * 21, 0),
        ("encrypted without a decrypter", "a.b.c.d.e", "a.b.c.d.e", 0),
    ],
)
def test_RefusesACall(name: str, body: str, signed: str, age: int) -> None:
    clock = Clock(_NOW)
    verifier = _verifier(clock, body_limit=20, replay=_replay(clock))
    request = _call("signing", signed, _NOW - age)
    request.body = body.encode()
    assert _refused(verifier, request)


def test_RefusesARepeatedCallWithoutAConfiguredGuard() -> None:
    verifier = _verifier(Clock(_NOW))
    verifier.verify(_call("signing", "{}"))
    assert _refused(verifier, _call("signing", "{}"))


def test_AcceptsARepeatedCallWhenTheGuardIsOff() -> None:
    verifier = _verifier(Clock(_NOW), replay=False)
    verifier.verify(_call("signing", "{}"))
    assert verifier.verify(_call("signing", "{}")) == b"{}"


def test_RefusesARepeatedCallAndOneWithoutASignature() -> None:
    clock = Clock(_NOW)
    verifier = _verifier(clock, replay=_replay(clock))
    verifier.verify(_call("signing", "1"))
    assert _refused(verifier, _call("signing", "1"))
    unsigned = Request("https://app.example.com/hook", "POST", Headers({}), b"a")
    assert _refused(verifier, unsigned)


def test_IsRefusedWhenTheHeaderHasOneMoreSignature() -> None:
    clock = Clock(_NOW)
    verifier = _verifier(clock, replay=_replay(clock))
    verifier.verify(_call("signing", "1"))
    again = _call("signing", "1")
    again.headers.set("zitadel-signature", again.headers["zitadel-signature"] + ",v1=ff")
    assert _refused(verifier, again)


def test_PassesWhenOneOfManySignaturesMatches() -> None:
    verifier = _verifier(Clock(_NOW))
    assert verifier.verify(_call("signing", "{}")) == b"{}"


def test_IsRefusedWhenNoneOfManySignaturesMatches() -> None:
    verifier = _verifier(Clock(_NOW))
    request = _call("signing", "{}")
    request.headers.set("zitadel-signature", _call("other", "{}").headers["zitadel-signature"])
    assert _refused(verifier, request)


class _Opens:
    def __init__(self, inner: str) -> None:
        self._inner = inner

    def decrypt(self, token: str) -> str:
        if token != "a.b.c.d.e":
            raise ZitadelAuthError("webhook_invalid")
        return self._inner


def test_OpensAnEncryptedBodyOnlyWithAGoodSignatureInside() -> None:
    clock = Clock(_NOW)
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


def test_RefusesABodyThatIsNotEncrypted() -> None:
    clock = Clock(_NOW)
    verifier = _verifier(clock, decrypter=_Opens(""), keys=lambda kid: [])
    assert _refused(verifier, _call("signing", "a.b.c.d.e"))


def test_IsRefusedAtTheLastMomentOfItsWindow() -> None:
    clock = Clock(_NOW)
    verifier = _verifier(clock, tolerance_seconds=60, replay=_replay(clock))
    verifier.verify(_call("signing", "{}", _NOW + 60))
    clock.time = _NOW + 120
    assert _refused(verifier, _call("signing", "{}", _NOW + 60))


def test_PassesOnThatTheKeysCannotBeReadNow() -> None:
    clock = Clock(_NOW)
    inner = ZitadelJwt(clock=clock).sign({"user": "ada"}, fake_signer("k"), {})

    def keys(kid: str | None) -> list[Any]:
        raise ZitadelAuthError("server_unavailable")

    verifier = _verifier(clock, decrypter=_Opens(inner), keys=keys)
    request = _call("signing", "a.b.c.d.e")
    assert code_of(lambda: verifier.verify(request)) == "server_unavailable"


@pytest.mark.parametrize(
    "options",
    [
        {"tolerance_seconds": 0},
        {"body_limit": 0},
        {"decrypter": _Opens("")},
        {"keys": lambda kid: []},
    ],
    ids=["tolerance", "bodyLimit", "decrypter", "keys"],
)
def test_RefusesAWrong(options: dict[str, Any]) -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        _verifier(Clock(_NOW), **options)
