import json
from typing import Any

import pytest
from helpers import answer, code_of

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.authzen.authzen import (
    ZitadelAuthZenConfig,
    ZitadelAuthZenDecider,
    ZitadelAuthZenSource,
    ZitadelEntity,
    ZitadelEvaluation,
)
from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import ZitadelV4Dialect
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.permission.permission import (
    ZitadelAction,
    ZitadelObjectRef,
    ZitadelQuestion,
)
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.proof.dpop import ZitadelDPoPSender
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer, fake_signer

_PDP = "https://pdp.example.com"


def test_Evaluate() -> None:
    issuer = ZitadelFakeIssuer()
    sent: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        if request.url.startswith("https://pdp.example.com"):
            sent.append(request)
            return Response(200, Headers(), json.dumps({"decision": True}).encode())
        return issuer(request, timeout)

    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=transport, clock=issuer.clock))

    decider = ZitadelAuthZenDecider(
        auth,
        ZitadelAuthZenConfig(endpoint="https://pdp.example.com/evaluation"),
    )
    question = ZitadelEvaluation(
        ZitadelEntity("identity", "ada"), "read", ZitadelEntity("list", "1")
    )
    assert decider.evaluate([question])[0].allowed
    assert sent[0].headers.get("authorization", "").startswith("Bearer ")
    decider, sent = _setup(lambda r: answer({"decision": True}), id_encoding="openfga")
    decider.evaluate([_q("a b\ufeffc\u3000d\x1ce\x85f")])
    assert json.loads(sent[0].body)["resource"]["id"] == "a%20b%EF%BB%BFc%E3%80%80d\x1ce\x85f"


def _setup(reply: Any, **config: Any) -> tuple[ZitadelAuthZenDecider, list[Request]]:
    sent: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        sent.append(request)
        return reply(request)

    source = ZitadelAuthZenSource(issuer=_PDP, transport=transport, timeout=1.0)
    config.setdefault("endpoint", _PDP)
    return ZitadelAuthZenDecider(source, ZitadelAuthZenConfig(**config)), sent


def _q(id: str = "1") -> ZitadelEvaluation:
    return ZitadelEvaluation(ZitadelEntity("identity", "a:b"), "read", ZitadelEntity("list", id))


def _asked(*objects: ZitadelObjectRef | None) -> list[ZitadelQuestion]:
    ada = ZitadelV4Dialect().principal({"sub": "ada"}, None)
    return [ZitadelQuestion(ada, ZitadelAction("read"), item) for item in objects]


def test_AsksOneQuestionAndReadsTheDecision() -> None:
    decider, sent = _setup(lambda r: answer({"decision": True}))
    assert [a.allowed for a in decider.evaluate([_q()])] == [True]
    assert sent[0].url == f"{_PDP}/access/v1/evaluation"


def test_AsksSeveralQuestionsInOneCall() -> None:
    decider, sent = _setup(
        lambda r: answer({"evaluations": [{"decision": True}, {"decision": False}]})
    )
    assert [a.allowed for a in decider.evaluate([_q("1"), _q("2")])] == [True, False]
    assert sent[0].url == f"{_PDP}/access/v1/evaluations"


def test_EncodesIDsForOpenFGA() -> None:
    decider, sent = _setup(lambda r: answer({"decision": False}), id_encoding="openfga")
    decider.evaluate(
        [ZitadelEvaluation(ZitadelEntity("identity", "u:1"), "read", ZitadelEntity("doc", "1"))]
    )
    assert json.loads(sent[0].body)["subject"] == {"type": "identity", "id": "u%3A1"}


def test_AsksOneByOneWhereTheServerHasNoPluralAddress() -> None:
    document = {
        "policy_decision_point": _PDP,
        "access_evaluation_endpoint": f"{_PDP}/one",
        "access_evaluations_endpoint": f"{_PDP}/many",
    }

    def reply(request: Request) -> Response:
        if ".well-known" in request.url:
            return answer(document)
        if request.url.endswith("/many"):
            return Response(404)
        return answer({"decision": True})

    decider, sent = _setup(reply, endpoint=None)
    assert [a.allowed for a in decider.evaluate([_q("1"), _q("2")])] == [True, True]
    assert [request.url for request in sent] == [
        f"{_PDP}/.well-known/authzen-configuration",
        f"{_PDP}/many",
        f"{_PDP}/one",
        f"{_PDP}/one",
    ]


def test_ReadsAYesAndThenANoAsARefusalOfTheRest() -> None:
    evaluations = [{"decision": True}, {"decision": False}]
    decider, _ = _setup(lambda r: answer({"evaluations": evaluations}))
    decided = decider.evaluate([_q("1"), _q("2"), _q("3")])
    assert [a.allowed for a in decided] == [True, False, False]


def test_FailsOnAnythingButABooleanDecision() -> None:
    decider, _ = _setup(
        lambda r: answer({"evaluations": [{"decision": "true"}, {"decision": True}]})
    )
    assert code_of(lambda: decider.evaluate([_q(), _q()])) == "server_unavailable"


@pytest.mark.parametrize("body", [{"evaluations": []}, "x"], ids=["an empty list", "a text"])
def test_FailsOnTheAnswer(body: Any) -> None:
    decider, _ = _setup(lambda r: answer(body))
    assert code_of(lambda: decider.evaluate([_q(), _q()])) is not None


def test_LimitsTheNumberOfQuestionsAndRequiresHTTPS() -> None:
    decider, _ = _setup(lambda r: answer({}), max_evaluations=1)
    assert code_of(lambda: decider.evaluate([_q("1"), _q("2")])) == "config_invalid"
    with pytest.raises(ZitadelAuthError) as raised:
        _setup(lambda r: answer({}), endpoint="http://pdp.example")
    assert raised.value.setting == "endpoint"


@pytest.mark.parametrize(
    "reply",
    [
        Response(500, Headers(), b"{}"),
        Response(302),
        Response(201, Headers(), b'{"decision":true}'),
        answer({}),
        answer({"decision": "true"}),
        Response(200, Headers(), b"yes"),
    ],
    ids=[
        "status 500",
        "a redirect",
        "status 201",
        "no decision",
        "a text as the decision",
        "not JSON",
    ],
)
def test_FailsClosedFor(reply: Response) -> None:
    decider, _ = _setup(lambda r: reply)
    assert code_of(lambda: decider.evaluate([_q()])) is not None


def test_TakesAShortAnswerThatEndsWithANoOnlyForMCPCalls() -> None:
    decider, sent = _setup(lambda r: answer({"evaluations": [{"decision": False}]}))
    assert [a.allowed for a in decider.evaluate([_q("1"), _q("2")])] == [False, False]
    assert json.loads(sent[0].body)["options"] == {"evaluations_semantic": "deny_on_first_deny"}


@pytest.mark.parametrize(
    "issuer",
    [
        "https://a.example",
        "https://a.example/",
        "https://a.example/tenant1",
        "https://a.example/tenant1/",
    ],
)
def test_FindsTheEndpointsOf(issuer: str) -> None:
    document = {
        "policy_decision_point": issuer,
        "access_evaluation_endpoint": f"{_PDP}/v1/one",
    }
    sent: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        sent.append(request)
        if ".well-known" in request.url:
            return answer(document)
        return answer({"decision": True})

    source = ZitadelAuthZenSource(issuer=issuer, transport=transport, timeout=1.0)
    decider = ZitadelAuthZenDecider(source, ZitadelAuthZenConfig())
    decider.evaluate([_q()])
    decider.evaluate([_q("1"), _q("2")])
    address = "https://a.example/.well-known/authzen-configuration"
    if "tenant1" in issuer:
        address += "/tenant1"
    assert [request.url for request in sent] == [
        address,
        f"{_PDP}/v1/one",
        f"{_PDP}/v1/one",
        f"{_PDP}/v1/one",
    ]


@pytest.mark.parametrize(
    "document",
    [
        {
            "policy_decision_point": "https://other.example",
            "access_evaluation_endpoint": f"{_PDP}/one",
        },
        {"policy_decision_point": _PDP},
        {"policy_decision_point": _PDP, "access_evaluation_endpoint": "http://plain.example"},
    ],
    ids=["another point", "no endpoint", "a plain endpoint"],
)
def test_RefusesTheMetadata(document: dict[str, str]) -> None:
    decider, sent = _setup(lambda r: answer(document), endpoint=None)
    assert code_of(lambda: decider.evaluate([_q()])) == "config_invalid"
    assert len(sent) == 1


@pytest.mark.parametrize(
    "address", ["http://localhost:x@evil.example.com", "https://a@pdp.example"]
)
def test_RefusesTheEndpoint(address: str) -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        _setup(lambda r: answer({}), endpoint=address)
    assert raised.value.setting == "endpoint"


@pytest.mark.parametrize("decisions", [[True, True, False], [True, True, True]])
def test_RefusesTheLongerAnswer(decisions: list[bool]) -> None:
    evaluations = [{"decision": one} for one in decisions]
    decider, _ = _setup(lambda r: answer({"evaluations": evaluations}))
    assert code_of(lambda: decider.evaluate([_q("1"), _q("2")])) == "server_unavailable"


def test_RefusesAShortAnswerToADecision() -> None:
    decider, _ = _setup(lambda r: answer({"evaluations": [{"decision": False}]}))
    objects = (ZitadelObjectRef("list", "1"), ZitadelObjectRef("list", "2"))
    assert code_of(lambda: decider.decide(_asked(*objects))) == "server_unavailable"


def test_RefusesADecisionWithoutAnObject() -> None:
    decider, _ = _setup(lambda r: answer({"decision": True}))
    assert code_of(lambda: decider.decide(_asked(None))) == "config_invalid"


def test_FailsWithoutADecisionPoint() -> None:
    decider, _ = _setup(lambda r: answer({}), endpoint=None)
    assert code_of(lambda: decider.evaluate([_q()])) == "config_invalid"


@pytest.mark.parametrize(
    "body",
    [
        b'{"decision":true}{"decision":false}',
        b'{"decision":true,"context":"' + b"a" * (2 << 20) + b'"}',
        b'{"decision":true}' + b" " * (2 << 20) + b"x",
    ],
    ids=["more after the answer", "too large", "cut off"],
)
def test_RefusesAnAnswerThatIs(body: bytes) -> None:
    decider, _ = _setup(lambda r: Response(200, Headers(), body))
    assert code_of(lambda: decider.evaluate([_q()])) == "server_unavailable"


def test_AsksForEveryAnswer() -> None:
    decider, sent = _setup(
        lambda r: answer({"evaluations": [{"decision": True}, {"decision": False}]})
    )
    assert [a.allowed for a in decider.evaluate_all([_q("1"), _q("2")])] == [True, False]
    assert json.loads(sent[0].body)["options"] == {"evaluations_semantic": "execute_all"}


def test_AsksForEveryAnswerOfADecision() -> None:
    document = {
        "policy_decision_point": _PDP,
        "access_evaluation_endpoint": f"{_PDP}/one",
        "access_evaluations_endpoint": f"{_PDP}/many",
    }
    both = {"evaluations": [{"decision": True}, {"decision": False}]}
    decider, sent = _setup(
        lambda r: answer(document if ".well-known" in r.url else both), endpoint=None
    )
    ada = ZitadelV4Dialect().principal({"sub": "ada"}, None)
    questions = [
        ZitadelQuestion(ada, ZitadelAction("read"), ZitadelObjectRef("list", i)) for i in ("1", "2")
    ]
    assert [a.allowed for a in decider.decide(questions)] == [True, False]
    assert sent[-1].url == f"{_PDP}/many"
    assert json.loads(sent[-1].body)["options"] == {"evaluations_semantic": "execute_all"}


def test_SendsTheDPoPSchemeAndAProof() -> None:
    signer = fake_signer()
    proof = ZitadelDPoPSender(signer)

    class Source:
        def __init__(self) -> None:
            self.proof = proof

        def token(self) -> ZitadelAccessToken:
            return ZitadelAccessToken("bound")

    decider, sent = _setup(lambda r: answer({"decision": True}), token_source=Source())
    assert decider.evaluate([_q()])[0].allowed
    assert sent[0].headers.get("authorization") == "DPoP bound"
    assert sent[0].headers.get("dpop")


def test_EvaluateFailsClosed() -> None:
    for reply in (
        Response(500),
        Response(302, Headers({"location": "https://evil.example"})),
        answer({"decision": "true"}),
        answer({}),
        Response(200, Headers(), b"not json"),
    ):
        decider, _ = _setup(lambda r, reply=reply: reply)
        assert code_of(lambda: decider.evaluate([_q()])) is not None


def test_EvaluateAllAsksForEveryAnswer() -> None:
    decider, sent = _setup(lambda r: answer({"evaluations": [{"decision": False}]}))
    assert code_of(lambda: decider.evaluate_all([_q("1"), _q("2")])) == "server_unavailable"
    assert json.loads(sent[0].body)["options"]["evaluations_semantic"] == "execute_all"
    decider, _ = _setup(lambda r: answer({"evaluations": [{"decision": False}]}))
    assert [a.allowed for a in decider.evaluate([_q("1"), _q("2")])] == [False, False]
