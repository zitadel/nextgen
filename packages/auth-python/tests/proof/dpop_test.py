import pytest

from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.web import Request
from zitadel_auth.proof.dpop import ZitadelDPoPChecker, ZitadelDPoPSender
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.testkit.contracts import proof_checker_contract
from zitadel_auth.testkit.fakes import ZitadelFixedClock
from zitadel_auth.testkit.issuer import fake_signer
import pytest
import vectors

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.web import Headers, Request
from zitadel_auth.proof.dpop import ZitadelDPoPChecker
from zitadel_auth.proof.replay import ZitadelReplayGuard

_FILE = vectors.load("dpop")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_DPoPVectors(case: dict) -> None:
    clock = vectors.Clock(case["now"])
    checker = ZitadelDPoPChecker(
        ZitadelReplayGuard(ZitadelMemoryCache(clock=clock)),
        window_seconds=_FILE["window"],
        clock=clock,
    )
    headers = Headers({"authorization": f"DPoP {case['token']}"})
    if case.get("proof") is not None:
        proofs = case["proof"] if isinstance(case["proof"], list) else [case["proof"]]
        for proof in proofs:
            headers.add("dpop", proof)
    request = Request(case["url"], case["method"], headers)
    claims = {"cnf": {"jkt": case["jkt"]}} if case.get("jkt") else {}
    try:
        checker.check(request, claims)
        result = "ok"
    except ZitadelAuthError as error:
        result = error.server_error
    assert result == case["result"]


_URL = "https://api.example.com/orders"


def _dpop(**options):  # type: ignore[no-untyped-def]
    clock = ZitadelFixedClock()
    sender = ZitadelDPoPSender(fake_signer(), clock=clock)
    options.setdefault("clock", clock)
    checker = ZitadelDPoPChecker(
        ZitadelReplayGuard(ZitadelMemoryCache(clock=clock)), **options
    )
    token = ZitadelAccessToken("tok")
    claims = {"cnf": {"jkt": sender.thumbprint()}}
    return clock, sender, checker, token, claims


def _check_code(checker, request, claims):  # type: ignore[no-untyped-def]
    try:
        checker.check(request, claims)
    except ZitadelAuthError as error:
        return error.server_error
    return None


def test_DPoPSender() -> None:
    _, sender, checker, token, claims = _dpop()
    out = sender.prove(Request(_URL), token)
    assert out.headers.get("authorization") == "DPoP tok" and sender.algorithm() == "ES256"
    assert _check_code(checker, out, claims) is None
    assert "authorization" not in sender.prove(Request(_URL), None).headers


def test_AProofWorksOnce() -> None:
    _, sender, checker, token, claims = _dpop()
    out = sender.prove(Request(_URL), token)
    checker.check(out, claims)
    with pytest.raises(ZitadelAuthError) as raised:
        checker.check(out, claims)
    assert raised.value.code == "proof_repeated"


def test_AProofNeedsOneTokenOfTheDPoPScheme() -> None:
    _, sender, checker, token, claims = _dpop()
    out = sender.prove(Request(_URL), token)
    for value, name in (
        ("Bearer tok", "invalid_token"),
        ("DPoP tok, DPoP tok", "invalid_dpop_proof"),
        ("DPoP other", "invalid_dpop_proof"),
    ):
        headers = out.headers.copy()
        headers.set("authorization", value)
        assert _check_code(checker, Request(_URL, "GET", headers), claims) == name
    assert _check_code(checker, out, {}) == "invalid_token"


def test_DPoPTargets() -> None:
    _, sender, checker, token, claims = _dpop()
    out = sender.prove(Request(_URL + "?a=1"), token)
    for url, method in (("https://api.example.com/other", "GET"), (_URL, "POST")):
        moved = Request(url, method, out.headers)
        assert _check_code(checker, moved, claims) == "invalid_dpop_proof"
    assert _check_code(checker, Request(_URL + "?b=2", "GET", out.headers), claims) is None


def test_DPoPNonce() -> None:
    clock = ZitadelFixedClock()
    sealer = ZitadelSealer([ZitadelSecret("n" * 32)])
    _, sender, checker, token, claims = _dpop(nonce=sealer)
    with pytest.raises(ZitadelAuthError) as raised:
        checker.check(sender.prove(Request(_URL), token), claims)
    assert raised.value.server_error == "use_dpop_nonce"
    nonce = raised.value.headers.get("dpop-nonce")  # type: ignore[attr-defined]
    assert not list(checker.check(sender.prove(Request(_URL), token, nonce), claims))
    assert clock.now()


def test_DPoPConfiguration() -> None:
    replay = ZitadelReplayGuard(ZitadelMemoryCache())
    for options in ({"window_seconds": 301}, {"window_seconds": 0}, {"algorithms": ["HS256"]}):
        with pytest.raises(ZitadelAuthError):
            ZitadelDPoPChecker(replay, **options)
    with pytest.raises(ZitadelAuthError):
        ZitadelDPoPSender(None)  # type: ignore[arg-type]


def test_DPoPCheckerContract() -> None:
    clock, sender, checker, token, claims = _dpop()
    for case in proof_checker_contract(
        lambda: checker, claims, lambda: sender.prove(Request(_URL), token)
    ):
        case.run()
