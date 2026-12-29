import base64
import hashlib

import pytest

from zitadel_auth.authorize.authorize import (
    ZitadelAssurance,
    ZitadelAssuranceStep,
    ZitadelAuthorizeAnswer,
    ZitadelAuthorizeRequest,
    ZitadelIssuerStep,
    ZitadelPkceStep,
    ZitadelResourceStep,
    ZitadelStateStep,
    assurance_from_wire,
    assurance_to_wire,
    meets_assurance,
    random_value,
)
from zitadel_auth.failure.failure import ZitadelAuthError

_PKCE_DATA = {
    "cases": [
        {
            "verifier": "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk",
            "challenge": "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
        },
        {
            "verifier": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
            "challenge": "ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA",
        },
        {
            "verifier": "0123456789-._~ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh",
            "challenge": "i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8",
        },
    ]
}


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
    for case in _PKCE_DATA["cases"]:
        digest = hashlib.sha256(case["verifier"].encode()).digest()
        assert base64.urlsafe_b64encode(digest).rstrip(b"=").decode() == case["challenge"]
        if _canonical(case["verifier"]):
            assert _challenge(case["verifier"]) == case["challenge"]


def test_PKCEVectorOfRFC7636() -> None:
    verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
    assert _challenge(verifier) == "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"


def test_PKCEStep() -> None:
    step = ZitadelPkceStep()
    one, two = step.prepare(ZitadelAuthorizeRequest()), step.prepare(ZitadelAuthorizeRequest())
    assert one.verifier != two.verifier and len(one.verifier or "") >= 43
    assert dict(one.params)["code_challenge_method"] == "S256"


def test_PKCEStepNeverSendsTheVerifier() -> None:
    request = ZitadelPkceStep().prepare(ZitadelAuthorizeRequest())
    assert request.verifier
    assert request.verifier not in [value for _, value in request.params]


def test_PKCEStepRefusesAnAnswerWithoutAVerifier() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelPkceStep().accept(ZitadelAuthorizeAnswer(verifier=""))
    assert raised.value.code == "callback_invalid"


def test_RandomValueFailsWithoutRandomBytes() -> None:
    def no_random(length: int) -> bytes:
        raise RuntimeError("no random")

    with pytest.raises(RuntimeError, match="no random"):
        random_value(no_random)


def test_StateStep() -> None:
    step = ZitadelStateStep()
    request = step.prepare(ZitadelAuthorizeRequest((("client_id", "app"),)))
    assert dict(request.params)["state"] == request.state != request.nonce
    good = ZitadelAuthorizeAnswer(params={"state": ["s"]}, state="s")
    assert step.accept(good) == good
    for params in ({}, {"state": ["other"]}, {"state": ["s", "s"]}):
        with pytest.raises(ZitadelAuthError):
            step.accept(ZitadelAuthorizeAnswer(params=params, state="s"))


def test_IssuerStep() -> None:
    step = ZitadelIssuerStep()
    step.accept(ZitadelAuthorizeAnswer(issuer="https://a"))
    step.accept(ZitadelAuthorizeAnswer(params={"iss": ["https://a"]}, issuer="https://a"))
    for answer in (
        ZitadelAuthorizeAnswer(params={"iss": ["https://b"]}, issuer="https://a"),
        ZitadelAuthorizeAnswer(issuer="https://a", issuer_required=True),
    ):
        with pytest.raises(ZitadelAuthError):
            step.accept(answer)


def test_ResourceAndAssuranceSteps() -> None:
    resources = ZitadelResourceStep(["https://a.example", "https://b.example"])
    request = resources.prepare(ZitadelAuthorizeRequest())
    assert [v for k, v in request.params if k == "resource"] == [
        "https://a.example",
        "https://b.example",
    ]
    step = ZitadelAssuranceStep(ZitadelAssurance(mfa=True, max_age_seconds=60))
    values = dict(step.prepare(ZitadelAuthorizeRequest()).params)
    assert values["max_age"] == "60" and values["acr_values"] == "mfa"


def test_AssuranceMet() -> None:
    def met(assurance: ZitadelAssurance, **seen: object) -> bool:
        values: dict = {"acr": None, "amr": (), "auth_time": 1000, **seen}
        return meets_assurance(
            assurance, **values, now=1100, leeway_seconds=10, mfa_acr_values=("mfa",)
        )

    assert met(ZitadelAssurance())
    assert not met(ZitadelAssurance(mfa=True))
    assert met(ZitadelAssurance(mfa=True), amr=("mfa",))
    assert met(ZitadelAssurance(mfa=True), acr="mfa")
    assert met(ZitadelAssurance(max_age_seconds=90))
    assert not met(ZitadelAssurance(max_age_seconds=89))
    assert not met(ZitadelAssurance(max_age_seconds=90), auth_time=None)
    assert not met(ZitadelAssurance(acr=("gold",)), acr="silver")


def test_AssuranceHasOneJSONForm() -> None:
    assurance = ZitadelAssurance(mfa=True, max_age_seconds=5, acr=("a",))
    wire = assurance_to_wire(assurance)
    assert assurance_from_wire(wire) == assurance
    assert assurance_to_wire(None) is None


def test_AssuranceWritesTheSharedNames() -> None:
    assurance = ZitadelAssurance(mfa=True, max_age_seconds=300, acr=("a",))
    assert assurance_to_wire(assurance) == {"mfa": True, "maxAgeSeconds": 300, "acrValues": ["a"]}
