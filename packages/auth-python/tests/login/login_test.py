from __future__ import annotations

from dataclasses import replace
from typing import Any
from urllib.parse import parse_qsl, urlencode, urlsplit, urlunsplit

import pytest
from helpers import answer, code_of, cookie_header, query, world

import zitadel_auth.login as login_package
from zitadel_auth.authorize.authorize import ZitadelAssurance
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.login.login import ZitadelLoginStartOptions
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.testkit.fakes import ZitadelFakeUser


def _browse(issuer: Any, redirect: Any, cookies: Any = None) -> Request:
    """Opens the login page and returns the callback request with the cookies."""
    back = issuer(Request(redirect.location)).headers.get("location")
    cookie = cookie_header(cookies or redirect.cookies)
    return Request(back, "GET", Headers({"cookie": cookie}))


def test_takes_the_user_and_the_team_of_the_login() -> None:
    issuer, auth = world()
    issuer.log_in(ZitadelFakeUser("ada", team="acme"))
    redirect = auth.login.start(
        ZitadelLoginStartOptions(return_to="/orders", scopes=[ZitadelScope("orders:read")])
    )
    sent = query(redirect.location)
    assert (sent["response_type"], sent["code_challenge_method"]) == ("code", "S256")
    result = auth.login.finish(_browse(issuer, redirect))
    session = result.session
    assert (session.user_id, session.team) == ("ada", "acme")
    assert session.server_session_id == "session-of-ada" and result.return_to == "/orders"
    assert "nonce" not in session.claims and session.tokens.refresh_token is not None
    # The server names no scope in its answer, so the asked ones are granted.
    assert "orders:read" in [str(s) for s in session.tokens.scopes]


def test_keeps_the_internal_parts_out_of_the_public_module() -> None:
    assert not hasattr(login_package, "ZitadelAttemptCookie")


def test_StartSendsTheScopesAndTheHints() -> None:
    _, auth = world()
    redirect = auth.login.start(
        ZitadelLoginStartOptions(team="t1", login_hint="a@b.c", prompt="login")
    )
    sent = query(redirect.location)
    assert "openid offline_access" in sent["scope"]
    assert "urn:zitadel:iam:org:id:t1" in sent["scope"].split(" ")
    assert (sent["login_hint"], sent["prompt"]) == ("a@b.c", "login")
    assert redirect.cookies[0].startswith("__Host-zitadel-attempt=")
    assert sent["state"] not in redirect.cookies[0]


@pytest.mark.parametrize(
    ("scopes", "expected"),
    [
        (None, "openid offline_access"),
        (["email"], "openid email"),
        (["offline_access"], "openid offline_access"),
        ([], "openid offline_access"),
    ],
)
def test_are_the_scopes_of_a_session_whose_answer_names_none(
    scopes: list[str] | None, expected: str
) -> None:
    config = {} if scopes is None else {"scopes": [ZitadelScope(s) for s in scopes]}
    _, auth = world(config)
    sent = query(auth.login.start().location)
    asked = [s for s in sent["scope"].split(" ") if not s.startswith("urn:")]
    assert " ".join(asked) == expected


def test_FinishRefusals() -> None:
    issuer, auth = world()
    callback = _browse(issuer, auth.login.start())

    def change(**values: str) -> Request:
        url = urlsplit(callback.url)
        params = {**dict(parse_qsl(url.query)), **values}
        changed = urlunsplit(url._replace(query=urlencode(params)))
        return Request(changed, "GET", callback.headers)

    for request, code in (
        (change(state="x"), "callback_invalid"),
        (change(iss="https://evil"), "issuer_mismatch"),
        (change(error="access_denied"), "login_refused"),
        (Request(callback.url), "callback_invalid"),
    ):
        assert code_of(lambda request=request: auth.login.finish(request)) == code
    # A code that the server refuses leaves no entry that lasts.
    issuer.answers["/token"] = lambda: Response(400, Headers(), b'{"error":"invalid_grant"}')
    assert code_of(lambda: auth.login.finish(change(code="junk"))) is not None
    del issuer.answers["/token"]
    issuer.clock.advance(2)
    auth.login.finish(callback)
    issuer.clock.advance(2)
    assert code_of(lambda: auth.login.finish(callback)) == "callback_invalid"
    _a_token_for_another_party_is_refused()


def _a_token_for_another_party_is_refused() -> None:
    issuer, auth = world()
    for azp, code in (("another", "token_invalid"), (1, "token_invalid"), (issuer.client_id, None)):
        issuer.claims = {**issuer.claims, "azp": azp}
        callback = _browse(issuer, auth.login.start())
        assert code_of(lambda callback=callback: auth.login.finish(callback)) == code


class _Refusing:
    def after_login(self, session: Any) -> Any:
        raise RuntimeError("no")


class _Raising:
    def __init__(self, cause: Exception) -> None:
        self.cause = cause

    def after_login(self, session: Any) -> Any:
        raise self.cause


class _OtherUser:
    def after_login(self, session: Any) -> Any:
        return session.replace(user_id="mallory")


class _Appending:
    def __init__(self, name: str) -> None:
        self.name = name

    def prepare(self, request: Any) -> Any:
        return replace(request, params=(*request.params, (self.name, "mine")))

    def accept(self, answer: Any) -> Any:
        return answer


def test_HookRefuses() -> None:
    issuer, auth = world(login_hooks=[_Refusing()])
    callback = _browse(issuer, auth.login.start())
    assert code_of(lambda: auth.login.finish(callback)) == "login_refused"


def test_runs_the_hooks_and_keeps_the_cause_of_a_refusal() -> None:
    cause = RuntimeError("blocked")
    issuer, auth = world(login_hooks=[_Raising(cause)])
    callback = _browse(issuer, auth.login.start())
    with pytest.raises(ZitadelAuthError) as error:
        auth.login.finish(callback)
    assert error.value.cause is cause


def test_does_not_let_a_hook_change_the_user() -> None:
    issuer, auth = world(login_hooks=[_OtherUser()])
    callback = _browse(issuer, auth.login.start())
    assert code_of(lambda: auth.login.finish(callback)) == "config_invalid"


def test_refuses_an_expired_attempt() -> None:
    issuer, auth = world()
    callback = _browse(issuer, auth.login.start())
    issuer.clock.advance(601)
    assert code_of(lambda: auth.login.finish(callback)) == "callback_invalid"


def test_refuses_an_id_token_with_another_nonce() -> None:
    issuer, auth = world()
    callback = _browse(issuer, auth.login.start())
    other = issuer.token({"aud": issuer.client_id, "nonce": "other"}, {"typ": "JWT"})
    issuer.answers["/token"] = lambda: answer(
        {
            "access_token": issuer.token(),
            "id_token": other,
            "refresh_token": "refresh-1",
            "token_type": "Bearer",
            "expires_in": 300,
        }
    )
    assert code_of(lambda: auth.login.finish(callback)) == "token_invalid"


def test_refuses_another_team_than_the_requested_one() -> None:
    issuer, auth = world()
    issuer.log_in(ZitadelFakeUser("ada", team="acme"))
    callback = _browse(issuer, auth.login.start(ZitadelLoginStartOptions(team="t1")))
    assert code_of(lambda: auth.login.finish(callback)) == "login_refused"


def test_refuses_a_login_that_is_too_weak() -> None:
    issuer, auth = world()
    redirect = auth.login.start(ZitadelLoginStartOptions(assurance=ZitadelAssurance(mfa=True)))
    callback = _browse(issuer, redirect)
    assert code_of(lambda: auth.login.finish(callback)) == "assurance_required"


class _Replacing:
    def prepare(self, request: Any) -> Any:
        return replace(request, params=request.with_values({"state": "mine"}))

    def accept(self, answer: Any) -> Any:
        return answer


class _Setting:
    def __init__(self, name: str) -> None:
        self.name = name

    def prepare(self, request: Any) -> Any:
        return replace(request, params=request.with_values({self.name: "mine"}))

    def accept(self, answer: Any) -> Any:
        return answer


def test_does_not_let_an_own_step_replace_a_security_value() -> None:
    _, auth = world(authorize_steps=[_Replacing()])
    assert code_of(auth.login.start) == "config_invalid"
    for name in ("scope", "request"):
        _, auth = world(authorize_steps=[_Setting(name)])
        assert code_of(auth.login.start) == "config_invalid", name


@pytest.mark.parametrize("name", ["scope", "state"])
def test_OwnStepCannotAppendASecurityValue(name: str) -> None:
    _, auth = world(authorize_steps=[_Appending(name)])
    assert code_of(auth.login.start) == "config_invalid"


def test_finishes_the_first_login_after_a_second_one_started() -> None:
    issuer, auth = world()
    first = auth.login.start()
    headers = Headers({"cookie": cookie_header(first.cookies)})
    second = auth.login.start(request=Request("https://app.example.com/", "GET", headers))
    auth.login.finish(_browse(issuer, first, second.cookies))


def test_keeps_the_resources_and_their_projects_in_the_session() -> None:
    payroll, calendar = "https://payroll.example.com", "https://calendar.example.com"
    issuer, auth = world()
    issuer.log_in(ZitadelFakeUser("ada"))
    redirect = auth.login.start(
        ZitadelLoginStartOptions(resources=[payroll, calendar], projects={payroll: "287456"})
    )
    result = auth.login.finish(_browse(issuer, redirect))
    exchange = next(one for one in issuer.requests if one.url.endswith("/token"))
    assert exchange.body["resource"] == [payroll, calendar]
    assert not result.session.resource_tokens
    assert result.session.requested_resources[payroll] == "287456"


def test_asks_for_the_audience_of_the_project_of_each_resource() -> None:
    payroll = "https://payroll.example.com"
    _, auth = world()
    redirect = auth.login.start(
        ZitadelLoginStartOptions(resources=[payroll], projects={payroll: "287456"})
    )
    assert "urn:zitadel:iam:org:project:id:287456:aud" in query(redirect.location)["scope"]


def test_refuses_a_project_of_a_resource_that_the_login_does_not_ask_for() -> None:
    payroll = "https://payroll.example.com"
    _, auth = world()
    start = ZitadelLoginStartOptions(projects={payroll: "287456"})
    assert code_of(lambda: auth.login.start(start)) == "config_invalid"


def test_uses_an_attempt_once() -> None:
    issuer, auth = world()
    callback = _browse(issuer, auth.login.start())
    auth.login.finish(callback)
    assert code_of(lambda: auth.login.finish(callback)) == "callback_invalid"


def test_refuses_an_answer_without_the_attempt_cookie() -> None:
    issuer, auth = world()
    redirect = auth.login.start()
    back = issuer(Request(redirect.location)).headers.get("location")
    assert code_of(lambda: auth.login.finish(Request(back, "GET", Headers()))) == "callback_invalid"


def test_names_every_resource_in_the_code_exchange() -> None:
    payroll, calendar = "https://payroll.example.com", "https://calendar.example.com"
    issuer, auth = world()
    issuer.log_in(ZitadelFakeUser("ada"))
    redirect = auth.login.start(ZitadelLoginStartOptions(resources=[payroll, calendar]))
    auth.login.finish(_browse(issuer, redirect))
    exchange = next(one for one in issuer.requests if one.url.endswith("/token"))
    assert exchange.body["resource"] == [payroll, calendar]
