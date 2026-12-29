import base64
from collections.abc import Callable

import pytest
from helpers import Clock, code_of

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.jose.jose import ZitadelPemSigner, ZitadelPublicKey, ZitadelThumbprint
from zitadel_auth.port.transport import Headers, Request
from zitadel_auth.proof.dpop import public_request
from zitadel_auth.proof.signature import (
    ZitadelHttpSignatureChecker,
    ZitadelHttpSignatureSender,
    _base,
)
from zitadel_auth.testkit.fakes import ZitadelFixedClock
from zitadel_auth.testkit.issuer import fake_signer

_FILE = {
    "cases": [
        {
            "name": "get",
            "method": "GET",
            "url": "https://shop.example.com/orders?page=2",
            "headers": {
                "Signature": "sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:",
                "Signature-Input": 'sig1=("@method" "@authority" "@path" '
                '"@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
            },
            "valid": True,
        },
        {
            "name": "post with body",
            "method": "POST",
            "url": "https://shop.example.com/orders",
            "headers": {
                "Content-Digest": "sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:",
                "Signature": "sig1=:QlCCO4sLh37U2ejEXHejgH7b/FjqRj+uesJlUd06znblhryM6LAsSi0dmec3du07XA/Go0E/EcUIt1vdXxFruw==:",
                "Signature-Input": 'sig1=("@method" "@authority" "@path" "@query" '
                '"content-digest");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
            },
            "body": '{"a":1}',
            "valid": True,
        },
        {
            "name": "other method",
            "method": "DELETE",
            "url": "https://shop.example.com/orders?page=2",
            "headers": {
                "Signature": "sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:",
                "Signature-Input": 'sig1=("@method" "@authority" "@path" '
                '"@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
            },
            "valid": False,
        },
        {
            "name": "other host",
            "method": "GET",
            "url": "https://evil.example.com/orders?page=2",
            "headers": {
                "Signature": "sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:",
                "Signature-Input": 'sig1=("@method" "@authority" "@path" '
                '"@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
            },
            "valid": False,
        },
        {
            "name": "other query",
            "method": "GET",
            "url": "https://shop.example.com/orders?page=3",
            "headers": {
                "Signature": "sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:",
                "Signature-Input": 'sig1=("@method" "@authority" "@path" '
                '"@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
            },
            "valid": False,
        },
        {
            "name": "changed body",
            "method": "POST",
            "url": "https://shop.example.com/orders",
            "headers": {
                "Content-Digest": "sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:",
                "Signature": "sig1=:QlCCO4sLh37U2ejEXHejgH7b/FjqRj+uesJlUd06znblhryM6LAsSi0dmec3du07XA/Go0E/EcUIt1vdXxFruw==:",
                "Signature-Input": 'sig1=("@method" "@authority" "@path" "@query" '
                '"content-digest");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
            },
            "body": '{"a":2}',
            "valid": False,
        },
        {
            "name": "no signature",
            "method": "GET",
            "url": "https://shop.example.com/orders?page=2",
            "headers": {
                "Signature-Input": 'sig1=("@method" "@authority" "@path" '
                '"@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"'
            },
            "valid": False,
        },
        {
            "name": "expires later",
            "method": "GET",
            "url": "https://shop.example.com/orders?page=2",
            "headers": {
                "Signature": "sig1=:NIuier8NMAEIcB5g7lS0ybHpMP/p5mmURFTn3nbAcPhoBadAK9SURd8np1nyNJGCaywdRBc5asJDP44BlX8oZw==:",
                "Signature-Input": 'sig1=("@method" "@authority" "@path" '
                '"@query");created=1800000000;expires=1800000030;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
            },
            "valid": True,
        },
        {
            "name": "expired by its own parameter",
            "method": "GET",
            "url": "https://shop.example.com/orders?page=2",
            "headers": {
                "Signature": "sig1=:PuN6Qqhx9SY2z1F6HXxvhSOn99zH/MdtSN1dXRB3bIok+Xb7PLz89mS8Yu2fJKF4FNinowYS38IbjKrIcfTbkA==:",
                "Signature-Input": 'sig1=("@method" "@authority" "@path" '
                '"@query");created=1800000000;expires=1799999970;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
            },
            "valid": False,
        },
        {
            "name": "expires that is not a number",
            "method": "GET",
            "url": "https://shop.example.com/orders?page=2",
            "headers": {
                "Signature": "sig1=:shWqhSc0ukRtJShx7Tm5CKz7cBsGLvXrNcSvwW+/NkfscMj8rOw5d5aZJvOyenNiC66DuHXzjZoA9wruET/SmQ==:",
                "Signature-Input": 'sig1=("@method" "@authority" "@path" '
                '"@query");created=1800000000;expires=soon;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
            },
            "valid": False,
        },
    ],
    "jwks": {
        "keys": [
            {
                "use": "sig",
                "kty": "EC",
                "kid": "ec-1",
                "crv": "P-256",
                "alg": "ES256",
                "x": "DB39wf8werXn6Yahl3T5FmjUe6EJwF3y628cx3TqfOM",
                "y": "sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM",
            },
            {
                "use": "sig",
                "kty": "EC",
                "x": "8rHJfdSBB109vCgKUOzhMbeH2cc-SOSbe7bYav5sado",
                "y": "5fcybzsB2qexlD8cnNO1en6lgMYWhXswgwun5dPOwBo",
                "crv": "P-256",
                "kid": "ec-2",
                "alg": "ES256",
            },
        ]
    },
    "maxAgeSeconds": 60,
    "now": 1800000000,
}


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_SignatureVectors(case: dict) -> None:
    keys = [
        ZitadelPublicKey(jwk=k, algorithm=k.get("alg"), key_id=k.get("kid"))
        for k in _FILE["jwks"]["keys"]
    ]
    checker = ZitadelHttpSignatureChecker(
        keys, clock=Clock(_FILE["now"]), max_age_seconds=_FILE["maxAgeSeconds"]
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
    for form in ["{}.0", "+{}", "-{}", "{}e0", " {}", '"{}"', "0x{:x}"]:
        clock, signer, checker, request = _signed()
        created = str(int(clock.now()))
        headers = request.headers.copy()
        changed = headers.get("signature-input").replace(
            f"created={created}", f"created={form.format(int(created))}"
        )
        headers.set("signature-input", changed)
        params = changed.removeprefix("sig1=")
        names = ["@method", "@authority", "@path", "@query", "authorization", "content-digest"]
        signed = _base(request, names, params)
        assert signed is not None
        headers.set("signature", f"sig1=:{base64.b64encode(signer.sign(signed)).decode()}:")
        assert _code(checker, Request(_API, "POST", headers, request.body)) == "proof_invalid"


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


def _pair() -> tuple[
    ZitadelFixedClock, ZitadelPemSigner, ZitadelHttpSignatureSender, ZitadelHttpSignatureChecker
]:
    clock = ZitadelFixedClock()
    signer = fake_signer()
    sender = ZitadelHttpSignatureSender(signer, clock=clock)
    checker = ZitadelHttpSignatureChecker([signer.public_key()], clock=clock)
    return clock, signer, sender, checker


def test_AddedBodyIsRefused() -> None:
    _, _, checker, request = _signed(b"", method="GET")
    added = Request(_API, "POST", request.headers, b"x")
    assert _code(checker, added) == "proof_invalid"


def test_ASignedBodyThatIsRemovedOrEmptiedIsRefused() -> None:
    _, _, checker, request = _signed(b'{"amount":1}')
    assert _code(checker, Request(_API, "POST", request.headers)) == "proof_invalid"


def test_AMultipartBodyIsRefused() -> None:
    _, _, sender, checker = _pair()
    body = b'--x\r\nContent-Disposition: form-data; name="a"\r\n\r\n1\r\n--x--\r\n'
    request = sender.prove(
        Request(_API, "POST", Headers({"content-type": "multipart/form-data; boundary=x"}), body),
        ZitadelAccessToken("t"),
    )
    assert _code(checker, request) == "proof_invalid"


def test_TwoEqualRequestsOfTheSameSecondAreBothAccepted() -> None:
    clock, signer, sender, checker = _pair()
    first = sender.prove(Request(_API, "POST", body=b"{}"), ZitadelAccessToken("t"))
    second = sender.prove(Request(_API, "POST", body=b"{}"), ZitadelAccessToken("t"))
    assert _code(checker, first) is None
    assert _code(checker, second) is None


def test_ARequestWithoutABodyIsAccepted() -> None:
    _, _, checker, request = _signed(b"", method="GET")
    assert _code(checker, request) is None


def test_ANeedsAKey() -> None:
    assert code_of(lambda: ZitadelHttpSignatureChecker([])) == "config_invalid"


def test_ABodyOverOneMebibyteIsNotSigned() -> None:
    _, _, sender, _ = _pair()
    big = Request(_API, "POST", body=b"x" * ((1 << 20) + 1))
    assert code_of(lambda: sender.prove(big, ZitadelAccessToken("t"))) == "proof_invalid"


def test_ASignatureMayCoverThirtyTwoNames() -> None:
    _, signer, checker, request = _signed()
    names = [
        "@method",
        "@authority",
        "@path",
        "@query",
        "authorization",
        "content-digest",
    ] + [f"x-{index}" for index in range(26)]
    for index in range(26):
        request.headers.set(f"x-{index}", "1")
    params = request.headers.get("signature-input").removeprefix("sig1=")
    params = "(" + " ".join(f'"{name}"' for name in names) + ")" + params[params.index(")") + 1 :]
    covered = _base(request, names, params)
    assert covered is not None
    request.headers.set("signature-input", f"sig1={params}")
    request.headers.set(
        "signature", f"sig1=:{base64.b64encode(signer.sign(covered)).decode()}:"
    )
    assert _code(checker, request) is None


def test_ASignedRequestOverTheLimitOfSigningIsRefused() -> None:
    _, _, sender, _ = _pair()
    long = Request(f"https://api.example.com/{'a' * 65_536}")
    assert code_of(lambda: sender.prove(long, ZitadelAccessToken("t"))) == "credential_failed"


def test_ASignedAddressWithoutItsDefaultPortIsSigned() -> None:
    _, _, checker, request = _signed()
    moved = Request("http://internal:8080/orders", request.method, request.headers, request.body)
    seen = public_request(moved, "https://api.example.com:443")
    assert _code(checker, seen) is None


def _another_token(request: Request) -> Request:
    headers = request.headers.copy()
    headers.set("authorization", "Bearer other")
    return Request(request.url, request.method, headers, request.body)


def _without_signature(request: Request) -> Request:
    headers = request.headers.copy()
    headers.delete("signature-input")
    return Request(request.url, request.method, headers, request.body)


_CHANGES: dict[str, Callable[[Request], Request]] = {
    "another method": lambda r: Request(_API, "PUT", r.headers, r.body),
    "another address": lambda r: Request(
        "https://api.example.com/other?a=1", r.method, r.headers, r.body
    ),
    "another token": _another_token,
    "no signature": _without_signature,
}


@pytest.mark.parametrize("name", list(_CHANGES))
def test_ASignedRequestIsRefusedWhenItChanges(name: str) -> None:
    _, _, checker, request = _signed()
    assert _code(checker, _CHANGES[name](request)) == "proof_invalid"
