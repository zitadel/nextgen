import base64
import hashlib
import time
from urllib.parse import urlencode

import pytest

import zitadel_auth.authorize as authorize_package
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
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.login.redirect import ZitadelAttemptCookie, ZitadelLoginAttempt
from zitadel_auth.port.transport import Headers, Request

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

_ANSWER = ZitadelAuthorizeAnswer(
    params={"state": ["s"]},
    state="s",
    nonce="n",
    verifier="v",
    issuer="https://a.example",
    issuer_required=False,
)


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


def _s256(verifier: str) -> str:
    digest = hashlib.sha256(verifier.encode()).digest()
    return base64.urlsafe_b64encode(digest).rstrip(b"=").decode()


def test_KeepsTheInternalPartsOutOfThePublicModule() -> None:
    assert not hasattr(authorize_package, "random_value")


def test_GivesTheChallengeOfTheRFC() -> None:
    verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
    assert _challenge(verifier) == "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"


def test_AddsANewStateAndNonceWithoutChangingTheRequest() -> None:
    request = ZitadelAuthorizeRequest()
    out = ZitadelStateStep().prepare(request)
    assert dict(out.params)["state"] == out.state
    assert out.state != out.nonce
    assert request.params == ()


def test_AcceptsTheStateOfTheAttempt() -> None:
    assert ZitadelStateStep().accept(_ANSWER) == _ANSWER


@pytest.mark.parametrize("params", [{}, {"state": ["x"]}, {"state": ["s", "s"]}])
def test_RefusesTheAnswer(params: dict[str, list[str]]) -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelStateStep().accept(ZitadelAuthorizeAnswer(params=params, state="s"))
    assert raised.value.code == "callback_invalid"


def test_FailsWithoutRandomBytes() -> None:
    def no_random(length: int) -> bytes:
        raise RuntimeError("no random")

    with pytest.raises(RuntimeError, match="no random"):
        random_value(no_random)


def test_SendsTheS256ChallengeAndNeverTheVerifier() -> None:
    request = ZitadelPkceStep().prepare(ZitadelAuthorizeRequest())
    values = dict(request.params)
    assert values["code_challenge_method"] == "S256"
    assert values["code_challenge"] == _s256(request.verifier or "")
    assert request.verifier not in urlencode(request.params)


def test_RefusesAnAnswerWithoutAVerifier() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelPkceStep().accept(ZitadelAuthorizeAnswer(verifier=""))
    assert raised.value.code == "callback_invalid"


def test_AcceptsTheRightIssuerOrNoneIfNotAnnounced() -> None:
    step = ZitadelIssuerStep()
    assert step.accept(ZitadelAuthorizeAnswer(params={"iss": ["https://a"]}, issuer="https://a"))
    assert step.accept(ZitadelAuthorizeAnswer(issuer="https://a"))


def test_RefusesAnotherOrAMissingAnnouncedIssuer() -> None:
    step = ZitadelIssuerStep()
    for answer in (
        ZitadelAuthorizeAnswer(params={"iss": ["https://a/"]}, issuer="https://a"),
        ZitadelAuthorizeAnswer(issuer="https://a", issuer_required=True),
    ):
        with pytest.raises(ZitadelAuthError) as raised:
            step.accept(answer)
        assert raised.value.code == "issuer_mismatch"


def test_AddTheirParameters() -> None:
    resources = ZitadelResourceStep(["https://a/1", "https://a/2"])
    request = resources.prepare(ZitadelAuthorizeRequest())
    assert [v for k, v in request.params if k == "resource"] == ["https://a/1", "https://a/2"]
    step = ZitadelAssuranceStep(ZitadelAssurance(mfa=True, max_age_seconds=60))
    values = step.prepare(ZitadelAuthorizeRequest())
    assert urlencode(values.params) == "max_age=60&acr_values=mfa"


def test_RefusesAMaximumAgeOf0() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelAssuranceStep(ZitadelAssurance(max_age_seconds=0))
    assert raised.value.setting == "maxAgeSeconds"


@pytest.mark.parametrize(
    ("assurance", "login", "expected"),
    [
        (ZitadelAssurance(mfa=True), {"amr": ("mfa",)}, True),
        (ZitadelAssurance(mfa=True), {"acr": "mfa"}, True),
        (ZitadelAssurance(mfa=True), {"amr": ("pwd",)}, False),
        (ZitadelAssurance(acr=("gold",)), {"acr": "gold"}, True),
        (ZitadelAssurance(acr=("gold",)), {}, False),
        (ZitadelAssurance(max_age_seconds=60), {"auth_time": 50}, True),
        (ZitadelAssurance(max_age_seconds=10), {"auth_time": 50}, False),
        (ZitadelAssurance(max_age_seconds=10), {}, False),
    ],
)
def test_JWithJGivesS(
    assurance: ZitadelAssurance, login: dict[str, object], expected: bool
) -> None:
    values: dict = {"acr": None, "amr": (), "auth_time": None, **login}
    met = meets_assurance(
        assurance,
        **values,
        now=100,
        leeway_seconds=0,
        mfa_acr_values=("mfa",),
    )
    assert met is expected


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


def test_WritesTheSharedNames() -> None:
    assurance = ZitadelAssurance(mfa=True, max_age_seconds=300, acr=("a",))
    sealer = ZitadelSealer([ZitadelSecret("a" * 32)])
    attempt = ZitadelLoginAttempt(
        state="s",
        nonce="n",
        verifier="v",
        return_to="/",
        created_at=int(time.time()),
        assurance=assurance,
    )
    header = ZitadelAttemptCookie(sealer).write([attempt])
    value = header.split(";")[0].split("=", 1)[1]
    plain = sealer.open("attempt", value)
    assert plain is not None
    assert '"assurance":{"mfa":true,"maxAgeSeconds":300,"acrValues":["a"]}' in plain


def test_ReadsWhatItWrote() -> None:
    assurance = ZitadelAssurance(mfa=True, max_age_seconds=300, acr=("a",))
    jar = ZitadelAttemptCookie(ZitadelSealer([ZitadelSecret("a" * 32)]))
    attempt = ZitadelLoginAttempt(
        state="s",
        nonce="n",
        verifier="v",
        return_to="/",
        created_at=int(time.time()),
        assurance=assurance,
    )
    cookie = jar.write([attempt]).split(";")[0]
    request = Request("https://app.example.com/", "GET", Headers({"cookie": cookie}))
    assert jar.read(request)[0].assurance == assurance


@pytest.mark.parametrize("case", _PKCE_DATA["cases"], ids=lambda case: case["verifier"])
def test_GivesTheChallengeOfVerifier(case: dict[str, str]) -> None:
    assert _s256(case["verifier"]) == case["challenge"]
    if _canonical(case["verifier"]):
        assert _challenge(case["verifier"]) == case["challenge"]


def test_PKCEStep() -> None:
    step = ZitadelPkceStep()
    one, two = step.prepare(ZitadelAuthorizeRequest()), step.prepare(ZitadelAuthorizeRequest())
    assert one.verifier != two.verifier and len(one.verifier or "") >= 43
    assert dict(one.params)["code_challenge_method"] == "S256"
