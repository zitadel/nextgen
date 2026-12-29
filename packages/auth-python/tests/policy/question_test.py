from typing import Any
from urllib.parse import urlsplit

import pytest

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.policy.question import (
    ZitadelToolCall,
    ZitadelToolContext,
    ZitadelUrlQuestion,
    ZitadelUrlQuestions,
)
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.transport import Request
from zitadel_auth.testkit.fakes import ZitadelFakeUser
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer


def test_KeepsTheAnswerOfOneIssuerFromAnsweringTheOther() -> None:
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


def test_AsksWithALinkAndTakesTheAnswerOfThatUserOnce() -> None:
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


def _consent(link: str, opens: bool = True, **options: Any) -> tuple[ZitadelUrlQuestions, Any]:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(
        issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock, **options)
    )
    questions = ZitadelUrlQuestions(auth, "https://app.example.com/mcp")
    principal = auth.dialect.principal({"sub": "ada"}, None)
    context = ZitadelToolContext(principal, ZitadelToolCall("orders", {}), opens)
    error = ZitadelAuthError(
        "server_refused",
        server_error="consent_required",
        consent_url=link,
        consent_cause="orders",
    )
    return questions, (context, error, issuer)


def test_OffersTheConsentPageOfTheLoginServerAsALink() -> None:
    link = "https://issuer.example.com/ui/consent?id=1"
    questions, (context, error, issuer) = _consent(link)
    state = questions.consent(context, error)
    params = state.result["inputRequests"]["url"]["params"]
    assert params["mode"] == "url" and params["url"] == link
    assert all(link not in request.url for request in issuer.requests)


@pytest.mark.parametrize(
    "link",
    [
        "http://issuer.example.com/ui/consent",
        "https://evil.example/consent",
        "https://issuer.example.com@evil.example/consent",
        "https://issuer.example.com.evil.example/consent",
    ],
)
def test_AConsentLinkOffTheLoginServerIsRefused(link: str) -> None:
    questions, (context, error, _) = _consent(link)
    with pytest.raises(ZitadelAuthError) as refused:
        questions.consent(context, error)
    assert link not in str(refused.value)


def test_OffersALinkOnAListedConsentOrigin() -> None:
    link = "https://accounts.example.com/consent"
    questions, (context, error, _) = _consent(
        link, consent_origins=["https://accounts.example.com"]
    )
    params = questions.consent(context, error).result["inputRequests"]["url"]["params"]
    assert params["mode"] == "url" and params["url"] == link


def test_GivesTheTextWithoutALinkToAClientThatCannotOpenOne() -> None:
    link = "https://issuer.example.com/ui/consent?id=1"
    questions, (context, error, _) = _consent(link, opens=False)
    state = questions.consent(context, error)
    assert state.result is not None and state.result["isError"] is True
    assert link not in str(state.result)
    assert "https://" not in str(state.result)


@pytest.mark.parametrize(
    "link",
    [
        "https://other.example.com/consent",
        "http://consent.example.com/page",
        "https://user:pass@consent.example.com/page",
    ],
)
def test_RefusesTheLink(link: str) -> None:
    questions, (context, error, _) = _consent(
        link, consent_origins=["https://consent.example.com"]
    )
    with pytest.raises(ZitadelAuthError) as refused:
        questions.consent(context, error)
    assert "example.com" not in str(refused.value)


def test_RefusesAConsentOriginThatIsNotAnHttpsOrigin() -> None:
    issuer = ZitadelFakeIssuer()
    options = ZitadelAuthOptions(
        transport=issuer, clock=issuer.clock, consent_origins=["http://consent.example.com"]
    )
    with pytest.raises(ZitadelAuthError) as refused:
        ZitadelAuth(issuer.config(), options)
    assert refused.value.code == "config_invalid"
    assert "consentOrigins" in str(refused.value)


def _questions(
    opens: bool = True,
) -> tuple[ZitadelUrlQuestions, ZitadelToolContext, ZitadelFakeIssuer]:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    questions = ZitadelUrlQuestions(auth, "https://app.example.com/mcp")
    principal = auth.dialect.principal({"sub": "ada"}, None)
    context = ZitadelToolContext(principal, ZitadelToolCall("delete", {"id": 1}), opens)
    return questions, context, issuer


def test_RefusesAnotherUserAChangedLinkAndAnOldQuestion() -> None:
    questions, context, issuer = _questions()
    question = ZitadelUrlQuestion("/confirm", "Delete the list?")
    first = questions.ask(context, question)
    assert first.result is not None
    url = urlsplit(first.result["inputRequests"]["url"]["params"]["url"])
    eve = ZitadelFakeUser.named("eve").request("GET", f"/confirm?{url.query}", issuer.clock)
    with pytest.raises(ZitadelAuthError) as another:
        questions.answer(Request(eve.url, "POST", eve.headers))
    assert another.value.code == "permission_missing"
    changed = ZitadelFakeUser.named("ada").request("GET", f"/confirm?{url.query}x", issuer.clock)
    with pytest.raises(ZitadelAuthError) as changed_link:
        questions.answer(Request(changed.url, "POST", changed.headers))
    assert changed_link.value.code == "callback_invalid"
    issuer.clock.advance(601)
    late = ZitadelFakeUser.named("ada").request("GET", f"/confirm?{url.query}", issuer.clock)
    with pytest.raises(ZitadelAuthError) as old:
        questions.answer(Request(late.url, "POST", late.headers))
    assert old.value.code == "callback_invalid"


def test_GivesTheLinkAsTextToAClientThatCannotOpenOne() -> None:
    questions, context, _ = _questions(opens=False)
    state = questions.ask(context, ZitadelUrlQuestion("/confirm", "Delete the list?"))
    assert state.result is not None and state.result["isError"] is True
    assert "https://app.example.com/confirm?question=" in state.result["content"][0]["text"]


@pytest.mark.parametrize(
    "question",
    [
        ZitadelUrlQuestion("https://evil.example/x", "Delete the list?"),
        ZitadelUrlQuestion("//evil.example/x", "Delete the list?"),
        ZitadelUrlQuestion("/confirm", ""),
        ZitadelUrlQuestion("/confirm", "Delete the list?", 3601),
    ],
)
def test_Refuses(question: ZitadelUrlQuestion) -> None:
    questions, context, _ = _questions()
    with pytest.raises(ZitadelAuthError) as refused:
        questions.ask(context, question)
    assert refused.value.code == "config_invalid"
