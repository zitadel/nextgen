from __future__ import annotations

from concurrent.futures import ThreadPoolExecutor
from typing import Any

import pytest
from helpers import LIFETIME, Clock, browser, cookie_source, login, renewer, sealer

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import ZitadelV4Dialect
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.port.transport import Request
from zitadel_auth.session.session import ZitadelSessions
from zitadel_auth.session.sources import ZitadelMemoryStore, ZitadelStoredSession


def _error(work: Any) -> str | None:
    try:
        work()
    except ZitadelAuthError as error:
        return str(error.code)
    return None


def test_RenewsAnExpiringTokenAndReturnsTheNewCookie() -> None:
    clock = Clock(10_000)
    source = cookie_source(clock)
    answered = {
        "access_token": "access-new",
        "token_type": "Bearer",
        "expires_in": 600,
        "refresh_token": "refresh-new",
    }
    sessions = ZitadelSessions(source=source, renewer=renewer(clock, 200, answered), clock=clock)
    before = login(clock)
    before = before.replace(
        tokens=ZitadelTokenSet(
            access_token=before.tokens.access_token,
            refresh_token=before.tokens.refresh_token,
            expires_at=before.tokens.expires_at,
            scopes=(ZitadelScope("orders:read"),),
        )
    )
    cookies = source.save(before)
    clock.time += 600
    opened = sessions.open(browser(cookies))
    assert opened.session is not None and opened.cookies
    assert opened.session.access_token().reveal() == "access-new"
    # An answer without scope keeps the scopes.
    assert [str(s) for s in opened.session.tokens.scopes] == ["orders:read"]


@pytest.mark.parametrize(
    ("offset", "code"),
    [
        pytest.param(620, "try_again", id="620 s later gives try_again"),
        pytest.param(690, "login_required", id="690 s later gives login_required"),
    ],
)
def test_NeverDeletesTheCookieAfterARefusalSLaterGivesTheCode(offset: int, code: str) -> None:
    clock = Clock(10_000)
    source = cookie_source(clock)
    sessions = ZitadelSessions(
        source=source, renewer=renewer(clock, 400, {"error": "invalid_request"}), clock=clock
    )
    cookies = source.save(login(clock))
    clock.time += offset
    opened = sessions.open(browser(cookies))
    assert opened.session is not None
    assert not any(c.startswith("__Host-zitadel-session=;") for c in opened.cookies)
    assert not opened.cookies
    assert _error(opened.session.access_token) == code


def test_EndsALoginWithoutARefreshTokenWithItsToken() -> None:
    clock = Clock(10_000)
    source = cookie_source(clock)
    sessions = ZitadelSessions(
        source=source, renewer=renewer(clock, 400, {"error": "invalid_request"}), clock=clock
    )
    last = login(
        clock,
        tokens=ZitadelTokenSet(access_token=ZitadelAccessToken("a"), expires_at=clock.now() + 600),
    )
    cookies = source.save(last)
    clock.time += 600
    assert sessions.open(browser(cookies)).session is None


def test_EndsAStoredSessionAfterARefusal() -> None:
    clock = Clock(10_000)
    store = ZitadelMemoryStore()
    source = ZitadelStoredSession(sealer=sealer(), lifetime=LIFETIME, store=store, clock=clock)
    sessions = ZitadelSessions(
        source=source, renewer=renewer(clock, 400, {"error": "invalid_grant"}), clock=clock
    )
    cookies = source.save(login(clock))
    clock.time += 600
    try:
        opened = sessions.open(browser(cookies))
    except ZitadelAuthError as ended:
        assert ended.code == "renewal_refused"
    else:
        assert opened.session is None
    assert store.read("s1") is None


def test_clears_the_cookie_of_an_expired_session() -> None:
    clock = Clock(10_000)
    source = cookie_source(clock)
    sessions = ZitadelSessions(source=source, clock=clock)
    cookies = source.save(login(clock))
    clock.time += LIFETIME.idle_seconds + 1

    opened = sessions.open(browser(cookies))

    assert opened.session is None
    assert len(opened.cookies) == 10
    assert all("Max-Age=0" in cookie for cookie in opened.cookies)
    assert opened.cookies[0].startswith("__Host-zitadel-session=;")


def test_clears_the_stored_cookie_of_an_expired_session() -> None:
    clock = Clock(10_000)
    store = ZitadelMemoryStore()
    source = ZitadelStoredSession(sealer=sealer(), lifetime=LIFETIME, store=store, clock=clock)
    sessions = ZitadelSessions(source=source, clock=clock)
    cookies = source.save(login(clock))
    clock.time += LIFETIME.idle_seconds + 1

    opened = sessions.open(browser(cookies))

    assert opened.session is None
    assert len(opened.cookies) == 1 and "Max-Age=0" in opened.cookies[0]
    assert store.read("s1") is None


def test_keeps_a_cookie_that_the_library_did_not_seal() -> None:
    clock = Clock(10_000)
    sessions = ZitadelSessions(source=cookie_source(clock), clock=clock)

    opened = sessions.open(browser(["__Host-zitadel-session=forged; Path=/"]))

    assert opened.session is None
    assert opened.cookies == ()


def test_SwitchesOnlyToTheActiveTeamWithoutANewLogin() -> None:
    clock = Clock(10_000)
    sessions = ZitadelSessions(
        source=cookie_source(clock),
        clock=clock,
        login_url=lambda team, origin: f"/auth/login?team={team}",
    )
    session = login(clock, team="a")
    assert sessions.switch_team(session, "a") is session
    with pytest.raises(ZitadelAuthError) as raised:
        sessions.switch_team(session, "b")
    assert (raised.value.code, raised.value.login_url) == ("login_required", "/auth/login?team=b")


def test_DescribesTheCaller() -> None:
    session = login(Clock(10_000), amr=("mfa",), actor="boss")
    principal = session.principal(ZitadelV4Dialect())
    assert (principal.kind, principal.id) == ("user", "ada")
    assert (principal.actor, principal.amr) == ("boss", ("mfa",))


def test_GivesThePrincipalTheGrantedScopes() -> None:
    clock = Clock(10_000)
    session = login(
        clock,
        tokens=ZitadelTokenSet(
            access_token=ZitadelAccessToken("a"),
            expires_at=clock.now() + 600,
            scopes=(ZitadelScope("orders:read"),),
        ),
    )
    principal = session.principal(ZitadelV4Dialect())
    scopes = [str(s) for s in principal.scopes]
    assert scopes == ["orders:read"]


def test_KeepsTheSessionWhenTheServerIsDown() -> None:
    clock = Clock(10_000)
    source = cookie_source(clock)
    sessions = ZitadelSessions(source=source, renewer=renewer(clock, 503, {}), clock=clock)
    cookies = source.save(login(clock))
    clock.time += 580
    opened = sessions.open(browser(cookies))
    assert opened.session is not None and _error(opened.session.access_token) is None
    clock.time += 20
    later = sessions.open(browser(cookies))
    assert later.session is not None
    assert _error(later.session.access_token) == "server_unavailable"


def test_WritesNoCookieWhenTheServerIsDownSoTheOldTokensAreNotSavedAgain() -> None:
    clock = Clock(10_000)
    source = cookie_source(clock)
    sessions = ZitadelSessions(source=source, renewer=renewer(clock, 503, {}), clock=clock)
    cookies = source.save(login(clock))
    clock.time += 580
    assert sessions.open(browser(cookies)).cookies == ()


def test_RenewsAStoredSessionOnceForParallelRequestsAndSavesIt() -> None:
    clock = Clock(10_000)
    calls: list[Request] = []
    store = ZitadelMemoryStore()
    source = ZitadelStoredSession(sealer=sealer(), lifetime=LIFETIME, store=store, clock=clock)
    answered = {
        "access_token": "access-new",
        "token_type": "Bearer",
        "expires_in": 600,
        "refresh_token": "refresh-new",
    }
    sessions = ZitadelSessions(
        source=source, renewer=renewer(clock, 200, answered, calls), clock=clock
    )
    cookies = source.save(login(clock))
    clock.time += 580
    with ThreadPoolExecutor(2) as pool:
        opened = list(pool.map(lambda _: sessions.open(browser(cookies)), range(2)))
    assert all(one.session is not None for one in opened)
    assert len(calls) == 1
    stored = sessions.load(browser(cookies))
    assert stored is not None and stored.tokens.refresh_token is not None
    assert stored.tokens.refresh_token.reveal() == "refresh-new"


def test_DoesNotRenewOnLoadSoThatNoCookieIsLost() -> None:
    clock = Clock(10_000)
    calls: list[Request] = []
    source = cookie_source(clock)
    sessions = ZitadelSessions(
        source=source, renewer=renewer(clock, 200, {"access_token": "new"}, calls), clock=clock
    )
    cookies = source.save(login(clock))
    clock.time += 580
    assert sessions.load(browser(cookies)) is not None
    assert calls == []


def test_GivesTheTokenUntilItExpiresThenTryAgain() -> None:
    clock = Clock(10_000)
    session = login(
        clock,
        tokens=ZitadelTokenSet(access_token=ZitadelAccessToken("a"), expires_at=clock.now() + 600),
    )
    assert session.access_token().reveal() == "a"
    clock.time += 600
    assert _error(session.access_token) == "try_again"


def test_NeedsALoginForAResourceThatItHasNoTokenFor() -> None:
    session = login(Clock(10_000))
    assert _error(lambda: session.access_token_for("https://api.example.com")) == "login_required"
