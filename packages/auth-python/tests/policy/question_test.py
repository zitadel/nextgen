from urllib.parse import urlsplit

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.policy.question import (
    ZitadelToolCall,
    ZitadelToolContext,
    ZitadelUrlQuestion,
    ZitadelUrlQuestions,
)
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.web import Request
from zitadel_auth.testkit.fakes import ZitadelFakeUser
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer


def test_AnAnswerUnderOneIssuerDoesNotAnswerTheOther() -> None:
    first = ZitadelFakeIssuer()
    other = ZitadelFakeIssuer("https://other.example.com", clock=first.clock)
    cache = ZitadelMemoryCache(clock=first.clock)
    auth = ZitadelAuth(
        first.config(), ZitadelAuthOptions(transport=first, clock=first.clock, cache=cache)
    )
    other_auth = ZitadelAuth(
        other.config(), ZitadelAuthOptions(transport=other, clock=first.clock, cache=cache)
    )
    questions = ZitadelUrlQuestions(auth, "https://app.example.com/mcp")
    other_questions = ZitadelUrlQuestions(other_auth, "https://app.example.com/mcp")
    principal = auth.dialect.principal({"sub": "ada"}, None)
    context = ZitadelToolContext(principal, ZitadelToolCall("delete", {"id": 1}), True)
    question = ZitadelUrlQuestion("/confirm", "Delete the list?")
    first_ask = questions.ask(context, question)
    assert first_ask.result is not None
    url = urlsplit(first_ask.result["inputRequests"]["url"]["params"]["url"])
    visit = ZitadelFakeUser.named("ada").request("GET", f"/confirm?{url.query}", first.clock)
    questions.answer(Request(visit.url, "POST", visit.headers)).complete()
    assert questions.ask(context, question).answered
    assert not other_questions.ask(context, question).answered


def test_AskURL() -> None:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    questions = ZitadelUrlQuestions(auth, "https://app.example.com/mcp")
    principal = auth.dialect.principal({"sub": "ada"}, None)
    context = ZitadelToolContext(principal, ZitadelToolCall("delete", {"id": 1}), True)
    question = ZitadelUrlQuestion("/confirm", "Delete the list?")
    first = questions.ask(context, question)
    assert not first.answered and first.result is not None
    url = urlsplit(first.result["inputRequests"]["url"]["params"]["url"])
    visit = ZitadelFakeUser.named("ada").request("GET", f"/confirm?{url.query}", issuer.clock)
    questions.answer(Request(visit.url, "POST", visit.headers)).complete()
    assert questions.ask(context, question).answered
    assert not questions.ask(context, question).answered
