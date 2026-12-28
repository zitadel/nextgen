import base64
import hashlib

import vectors

from zitadel_auth.authorize.authorize import ZitadelAuthorizeRequest, ZitadelPkceStep


def _challenge(verifier: str) -> str:
    step = ZitadelPkceStep(lambda length: base64.urlsafe_b64decode(verifier + "=="))
    request = step.prepare(ZitadelAuthorizeRequest(()))
    assert request.verifier == verifier
    return dict(request.params)["code_challenge"]


def _canonical(verifier: str) -> bool:
    try:
        raw = base64.urlsafe_b64decode(verifier + "=")
    except ValueError:
        return False
    return len(verifier) == 43 and base64.urlsafe_b64encode(raw).rstrip(b"=").decode() == verifier


def test_PKCEVectors() -> None:
    for case in vectors.load("pkce")["cases"]:
        digest = hashlib.sha256(case["verifier"].encode()).digest()
        assert base64.urlsafe_b64encode(digest).rstrip(b"=").decode() == case["challenge"]
        if _canonical(case["verifier"]):
            assert _challenge(case["verifier"]) == case["challenge"]
