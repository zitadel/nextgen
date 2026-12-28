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
