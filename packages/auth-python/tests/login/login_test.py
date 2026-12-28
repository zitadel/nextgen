from __future__ import annotations

import threading
import urllib.request
from dataclasses import replace
from typing import Any
from urllib.parse import parse_qsl, urlencode, urlsplit, urlunsplit

import pytest
from helpers import code_of, cookie_header, query, world

from zitadel_auth.authorize.authorize import ZitadelAssurance
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.login.login import ZitadelLoginStartOptions
from zitadel_auth.login.loopback import ZitadelLoopbackLogin
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.testkit.fakes import ZitadelFakeUser


def _browse(issuer: Any, redirect: Any, cookies: Any = None) -> Request:
    """Opens the login page and returns the callback request with the cookies."""
    back = issuer(Request(redirect.location)).headers.get("location")
    cookie = cookie_header(cookies or redirect.cookies)
    return Request(back, "GET", Headers({"cookie": cookie}))


def test_Login() -> None:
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


def test_HookRefuses() -> None:
    issuer, auth = world(login_hooks=[_Refusing()])
    callback = _browse(issuer, auth.login.start())
    assert code_of(lambda: auth.login.finish(callback)) == "login_refused"


def test_AssuranceRefused() -> None:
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


def test_OwnStepCannotReplaceSecurityValues() -> None:
    _, auth = world(authorize_steps=[_Replacing()])
    assert code_of(auth.login.start) == "config_invalid"
    for name in ("scope", "request"):
        _, auth = world(authorize_steps=[_Setting(name)])
        assert code_of(auth.login.start) == "config_invalid", name


def test_SecondTabStaysValid() -> None:
    issuer, auth = world()
    first = auth.login.start()
    headers = Headers({"cookie": cookie_header(first.cookies)})
    second = auth.login.start(request=Request("https://app.example.com/", "GET", headers))
    auth.login.finish(_browse(issuer, first, second.cookies))


def test_Loopback() -> None:
    issuer, auth = world()

    def open_browser(address: str) -> None:
        back = issuer(Request(address)).headers.get("location") or ""
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        threading.Thread(target=lambda: opener.open(back, timeout=5).read()).start()

    loopback = ZitadelLoopbackLogin(auth.login)
    assert loopback.login(open_browser, timeout=10).refresh_token is not None
    with pytest.raises(ZitadelAuthError, match="try_again"):
        loopback.login(lambda address: None, timeout=0.01)


def test_TheSessionKeepsTheResourcesOfTheLogin() -> None:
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
