import base64

import pytest
import vectors

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.jose.jose import ZitadelPublicKey, ZitadelThumbprint
from zitadel_auth.port.web import Headers, Request
from zitadel_auth.proof.signature import (
    ZitadelHttpSignatureChecker,
    ZitadelHttpSignatureSender,
    _base,
)
from zitadel_auth.testkit.fakes import ZitadelFixedClock
from zitadel_auth.testkit.issuer import fake_signer

_FILE = vectors.load("http_signature")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_SignatureVectors(case: dict) -> None:
    keys = [
        ZitadelPublicKey(jwk=k, algorithm=k.get("alg"), key_id=k.get("kid"))
        for k in _FILE["jwks"]["keys"]
    ]
    checker = ZitadelHttpSignatureChecker(
        keys, clock=vectors.Clock(_FILE["now"]), max_age_seconds=_FILE["maxAgeSeconds"]
    )
    request = Request(
        case["url"],
        case["method"],
        Headers(case["headers"]),
        (case.get("body") or "").encode(),
    )
    try:
        checker.check(request, {})
        passed = True
    except ZitadelAuthError:
        passed = False
    assert passed == case["valid"]


_API = "https://api.example.com/orders"


def _signed(body: bytes = b"{}", method: str = "POST", **options):  # type: ignore[no-untyped-def]
    clock = ZitadelFixedClock()
    signer = fake_signer()
    sender = ZitadelHttpSignatureSender(signer, clock=clock)
    checker = ZitadelHttpSignatureChecker([signer.public_key()], clock=clock, **options)
    request = sender.prove(Request(_API, method, body=body), ZitadelAccessToken("t"))
    return clock, signer, checker, request


def _code(checker, request, claims=None):  # type: ignore[no-untyped-def]
    try:
        checker.check(request, claims or {})
    except ZitadelAuthError as error:
        return str(error.code)
    return None


def test_Signature() -> None:
    _, _, checker, request = _signed()
    changed = Request(_API, "POST", request.headers, b"[]")
    assert _code(checker, changed) == "proof_invalid"
    assert _code(checker, request) is None


def test_AnEmptyBodyHasADigest() -> None:
    _, _, checker, request = _signed(b"")
    assert request.headers.get("content-digest")
    stripped = request.headers.copy()
    stripped.delete("content-digest")
    assert _code(checker, Request(_API, "POST", stripped)) == "proof_invalid"


def test_ReplayProtectionIsOnByDefault() -> None:
    _, _, checker, request = _signed()
    assert _code(checker, request) is None and _code(checker, request) == "proof_repeated"
    _, _, open_checker, request = _signed(replay=False)
    assert _code(open_checker, request) is None and _code(open_checker, request) is None


def test_AReplayAtTheLastMomentIsRefused() -> None:
    clock, _, checker, request = _signed()
    clock.advance(-60)
    assert _code(checker, request) is None
    clock.advance(120)
    assert _code(checker, request) == "proof_repeated"
    clock.advance(1)
    assert _code(checker, request) == "proof_invalid"


def test_ASecondFormOfTheSignatureIsStillAReplay() -> None:
    _, _, checker, request = _signed()
    checker.check(request, {})
    raw = base64.b64decode(request.headers.get("signature").split(":")[1])
    order = 0xFFFFFFFF00000000FFFFFFFFFFFFFFFFBCE6FAADA7179E84F3B9CAC2FC632551
    other = raw[:32] + (order - int.from_bytes(raw[32:], "big")).to_bytes(32, "big")
    headers = request.headers.copy()
    headers.set("signature", f"sig1=:{base64.b64encode(other).decode()}:")
    assert _code(checker, Request(_API, "POST", headers, request.body)) == "proof_repeated"


def test_ABoundTokenNeedsTheKeyOfTheSignature() -> None:
    _, signer, checker, request = _signed()
    wrong = {"cnf": {"jkt": "x"}}
    assert _code(checker, request, wrong) == "proof_invalid"
    bound = {"cnf": {"jkt": ZitadelThumbprint.of(signer.public_key())}}
    assert _code(checker, request, bound) is None


@pytest.mark.parametrize("form", ["{}.0", "+{}", "-{}", "{}e0", " {}"])
def test_TheCreationTimeIsDigitsOnly(form: str) -> None:
    clock, signer, checker, request = _signed()
    created = str(int(clock.now()))
    headers = request.headers.copy()
    changed = headers.get("signature-input").replace(
        f"created={created}", f"created={form.format(created)}"
    )
    headers.set("signature-input", changed)
    params = changed.removeprefix("sig1=")
    names = ["@method", "@authority", "@path", "@query", "authorization", "content-digest"]
    signed = _base(request, names, params)
    assert signed is not None
    headers.set("signature", f"sig1=:{base64.b64encode(signer.sign(signed)).decode()}:")
    assert _code(checker, Request(_API, "POST", headers, request.body)) == "proof_invalid"
