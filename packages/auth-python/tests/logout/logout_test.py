from dataclasses import replace
from typing import Any
from urllib.parse import urlencode, urlsplit

import pytest
import vectors
from helpers import code_of, get, query

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig, ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import (
    ZitadelAccessToken,
    ZitadelIdToken,
    ZitadelRefreshToken,
    ZitadelSecret,
)
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.logout.logout import ZitadelLogoutStartOptions
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.session.session import ZitadelUserSession
from zitadel_auth.session.sources import ZitadelMemoryStore, ZitadelStoredSession
from zitadel_auth.testkit.fakes import TEST_SECRET
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_FILE = vectors.load("logout")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_LogoutVectors(case: dict) -> None:
    clock = vectors.Clock(_FILE["now"])
    issuer = _FILE["issuer"]
    metadata = {
        "issuer": issuer,
        "authorization_endpoint": f"{issuer}/authorize",
        "token_endpoint": f"{issuer}/token",
        "jwks_uri": f"{issuer}/keys",
    }

    def transport(request: Request, timeout: float) -> Response:
        return vectors.json_response(_FILE["jwks"] if request.url.endswith("/keys") else metadata)

    secret = ZitadelSecret("s" * 32)
    lifetime = ZitadelLifetime(3600, 3600)
    auth = ZitadelAuth(
        ZitadelAuthConfig(
            issuer=issuer,
            client_id=_FILE["clientId"],
            redirect_url="https://app.example.com/auth/callback",
            secrets=(secret,),
            lifetime=lifetime,
        ),
        ZitadelAuthOptions(
            clock=clock,
            transport=transport,
            session_source=ZitadelStoredSession(
                store=ZitadelMemoryStore(),
                sealer=ZitadelSealer([secret]),
                lifetime=lifetime,
                clock=clock,
            ),
        ),
    )
    response = auth.logout.back_channel().receive(
        Request(
            "https://app.example.com/auth/backchannel-logout",
            "POST",
            Headers({"content-type": "application/x-www-form-urlencoded"}),
            urlencode({"logout_token": case["token"]}).encode(),
        )
    )
    assert (response.status == 200) == case["accepted"]


def _app(stored: bool = True, store: ZitadelMemoryStore | None = None) -> tuple[Any, ...]:
    issuer = ZitadelFakeIssuer()
    store = store or ZitadelMemoryStore()
    source = ZitadelStoredSession(
        sealer=ZitadelSealer([ZitadelSecret(TEST_SECRET)]),
        lifetime=ZitadelLifetime(3600, 86_400),
        store=store,
        clock=issuer.clock,
    )
    options = ZitadelAuthOptions(
        transport=issuer, clock=issuer.clock, session_source=source if stored else None
    )
    return issuer, ZitadelAuth(issuer.config(), options), store, source


def _log_in(issuer: ZitadelFakeIssuer, source: ZitadelStoredSession) -> list[str]:
    now = issuer.clock.now()
    session = ZitadelUserSession(
        clock=issuer.clock,
        id="session-ada",
        user_id="ada",
        server_session_id="sid-ada",
        created_at=now,
        last_used=now,
        tokens=ZitadelTokenSet(
            access_token=ZitadelAccessToken("access"),
            refresh_token=ZitadelRefreshToken("refresh"),
            id_token=ZitadelIdToken("id"),
            expires_at=now + 600,
        ),
    )
    return list(source.save(session))


def test_StartAndFinish() -> None:
    issuer, auth, store, source = _app()
    cookies = _log_in(issuer, source)
    redirect = auth.logout.start(
        get("/", cookies), ZitadelLogoutStartOptions(return_to="/goodbye", revoke_tokens=True)
    )
    sent = query(redirect.location)
    assert urlsplit(redirect.location).path == "/logout"
    assert sent["id_token_hint"] == "id" and sent["state"]
    assert store.read("session-ada") is None and "refresh" in issuer.revoked
    back = auth.logout.finish(get(f"/auth/logout/callback?state={sent['state']}", redirect.cookies))
    assert back.location == "/goodbye"
    wrong = get("/auth/logout/callback?state=x", redirect.cookies)
    assert code_of(lambda: auth.logout.finish(wrong)) == "callback_invalid"


def test_RevocationSkipsAResourceWithoutAToken() -> None:
    issuer, auth, _, source = _app()
    cookies = _log_in(issuer, source)
    session = source.load(get("/", cookies))
    assert session is not None
    source.save(session.replace(requested_resources={"https://payroll.example.com": None}))
    stored = source.load(get("/", cookies))
    assert stored is not None and len(stored.requested_resources) == 1
    auth.logout.start(get("/", cookies), ZitadelLogoutStartOptions(revoke_tokens=True))
    assert set(issuer.revoked) <= {"refresh", "access"} and "refresh" in issuer.revoked


def test_StartWithoutSessionAndForeignReturn() -> None:
    auth = _app()[1]
    options = ZitadelLogoutStartOptions(return_to="https://evil.example.com")
    assert auth.logout.start(get("/"), options).location == "/"


@pytest.mark.parametrize(
    ("value", "want"),
    [
        ("/orders?page=2", "/orders?page=2"),
        ("/", "/"),
        ("//evil.example.com", "/"),
        ("/\\evil.example.com", "/"),
        ("/%2F%2Fevil.example.com", "/"),
        ("/%5Cevil.example.com", "/"),
        ("https://evil.example.com/a", "/"),
        ("javascript:alert(1)", "/"),
        ("orders", "/"),
    ],
)
def test_LogoutOnlyReturnsToThisSite(value: str, want: str) -> None:
    options = ZitadelLogoutStartOptions(return_to=value)
    assert _app()[1].logout.start(get("/"), options).location == want


def _message(token: str) -> Request:
    headers = Headers({"content-type": "application/x-www-form-urlencoded"})
    body = urlencode({"logout_token": token}).encode()
    return Request("https://app.example.com/auth/backchannel-logout", "POST", headers, body)


class _Failing(ZitadelMemoryStore):
    """A store whose first deletion fails."""

    failed = False

    def delete_by_server_session(self, server_session_id: str) -> None:
        if not self.failed:
            self.failed = True
            raise OSError("the store is down")
        super().delete_by_server_session(server_session_id)


def test_BackChannel() -> None:
    issuer, auth, store, source = _app()
    receiver = auth.logout.back_channel()
    _log_in(issuer, source)
    token = issuer.logout_token(session_id="sid-ada")
    access = issuer.token({"aud": ["https://api"]})
    for one, want in ((access, 400), ("nonsense", 400), (token, 200), (token, 400)):
        assert receiver.receive(_message(one)).status == want
    assert store.read("session-ada") is None
    assert receiver.receive(get("/")).status == 405
    # A message can come again after a failure of the store.
    issuer, auth, store, source = _app(store=_Failing())
    receiver = auth.logout.back_channel()
    _log_in(issuer, source)
    message = issuer.logout_token(session_id="sid-ada")
    assert receiver.receive(_message(message)).status == 503
    issuer.clock.advance(2)
    for want in (200, 400):
        assert receiver.receive(_message(message)).status == want
    assert store.read("session-ada") is None
    _the_type_is_optional_and_the_event_is_an_object()


def _the_type_is_optional_and_the_event_is_an_object() -> None:
    issuer, auth, _, _ = _app()
    receiver = auth.logout.back_channel()
    claims = ZitadelJwt.peek(issuer.logout_token(session_id="sid-ada"))
    issuer.claims = {}
    event = "http://schemas.openid.net/event/backchannel-logout"
    cases: list[tuple[str | None, Any, int]] = [
        (None, {}, 200),
        ("Logout+JWT", {}, 200),
        ("at+jwt", {}, 400),
        ("logout+jwt", True, 400),
    ]
    for index, (typ, value, status) in enumerate(cases):
        body = {**claims, "jti": f"j{index}", "events": {event: value}}
        token = issuer.token(body, {"typ": typ})
        assert receiver.receive(_message(token)).status == status, typ


def test_BackChannelNeedsAnIndex() -> None:
    assert code_of(_app(stored=False)[1].logout.back_channel) == "config_invalid"


def test_AHostedLogoutClearsTheCookieWhenTheServerIsDown() -> None:
    def down(request: Request, timeout: float) -> Response:
        raise OSError("down")

    env = {
        "ZITADEL_URL": "https://id.example.com",
        "ZITADEL_PROJECT_ID": "abc",
        "ZITADEL_PROJECT_SECRET": "s",
    }
    config = replace(ZitadelAuthConfig.from_env(env), default_return_to="/bye")
    auth = ZitadelAuth(config, ZitadelAuthOptions(transport=down))
    headers = Headers({"cookie": "__Host-zitadel_session_abc=tok"})
    redirect = auth.logout.start(Request("https://app.example.com/auth/logout", "POST", headers))
    assert redirect.location == "/bye" and len(redirect.cookies) == 1
    assert "Max-Age=0" in redirect.cookies[0]
