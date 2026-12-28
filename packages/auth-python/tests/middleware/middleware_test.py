from __future__ import annotations

from dataclasses import replace
from typing import Any

import pytest
from helpers import answer

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelRefreshToken, ZitadelSecret
from zitadel_auth.dialect.dialect import ZitadelPrincipal, ZitadelV4Dialect
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.guard.guard import ZitadelGuardContext, keep_caller, wrap
from zitadel_auth.guard.guards import ZitadelAllGuards, ZitadelGuardParts, ZitadelLoginGuard
from zitadel_auth.middleware.middleware import ZitadelRouteHandler, ZitadelSessionMiddleware
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.permission.permission import ZitadelPermissions
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.session.session import ZitadelSessions
from zitadel_auth.session.sources import ZitadelCookieSession, ZitadelHostedSession
from zitadel_auth.testkit.fakes import TEST_SECRET, ZitadelFakeUser, ZitadelFixedClock, fake_user
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_APP = "https://app.example.com"


def test_SessionMiddleware() -> None:
    clock = ZitadelFixedClock()
    source = ZitadelCookieSession(
        sealer=ZitadelSealer([ZitadelSecret(TEST_SECRET)]),
        lifetime=ZitadelLifetime(3600, 3600),
        clock=clock,
    )
    middleware = ZitadelSessionMiddleware(
        ZitadelSessions(source=source, clock=clock), ZitadelV4Dialect()
    )

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        principal = context.principal
        return Response(200, Headers(), (principal.id if principal else "").encode())

    assert middleware.handle(ZitadelFakeUser("ada").request("GET", "/"), page).body == b"ada"
    assert middleware.handle(Request(f"{_APP}/"), page).body == b""


def test_ARefusedRenewalOfAnExpiredTokenNamesNoCaller() -> None:
    issuer = ZitadelFakeIssuer()
    issuer.answers["/token"] = lambda: answer({"error": "invalid_grant"}, 400)
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    user = fake_user(
        issuer.clock,
        tokens=ZitadelTokenSet(
            access_token=ZitadelAccessToken("fake-access-token"),
            expires_at=issuer.clock.now() - 61,
            refresh_token=ZitadelRefreshToken("r"),
        ),
    )
    cookie = "; ".join(one.split(";", 1)[0] for one in auth.sessions.save(user))
    seen: list[ZitadelGuardContext] = []

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        seen.append(context)
        return Response(200)

    auth.middleware().handle(Request(f"{_APP}/", "GET", Headers({"cookie": cookie})), page)
    assert seen[0].principal is None
    assert seen[0].session is not None


def test_KeepsTheCheckedCallerBehindTheSessionMiddleware() -> None:
    clock = ZitadelFixedClock()
    source = ZitadelCookieSession(
        sealer=ZitadelSealer([ZitadelSecret(TEST_SECRET)]),
        lifetime=ZitadelLifetime(3600, 3600),
        clock=clock,
    )
    middleware = ZitadelSessionMiddleware(
        ZitadelSessions(source=source, clock=clock), ZitadelV4Dialect()
    )
    request = ZitadelFakeUser("ada").request("GET", "/")
    keep_caller(request, ZitadelPrincipal(kind="user", id="bob"))

    def page(found: Request, context: ZitadelGuardContext) -> Response:
        principal, session = context.principal, context.session
        return Response(200, Headers(), f"{principal.id},{session}".encode())

    assert middleware.handle(request, page).body == b"bob,None"


def test_ASessionMiddlewareOfAnotherInstanceDoesNotTakeTheCallerOfThisOne() -> None:
    issuer = ZitadelFakeIssuer()
    options = ZitadelAuthOptions(transport=issuer, clock=issuer.clock)
    auth = ZitadelAuth(issuer.config(), options)
    other = ZitadelAuth(replace(issuer.config(), secrets=(ZitadelSecret("o" * 32),)), options)
    cookie = "; ".join(one.split(";", 1)[0] for one in auth.sessions.save(fake_user(issuer.clock)))

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        return Response(200, Headers(), f"{context.principal},{context.session}".encode())

    def behind(request: Request, context: ZitadelGuardContext) -> Response:
        return other.middleware().handle(request, page)

    login = auth.guards.login()

    for guard in (login, ZitadelAllGuards(login, login)):
        response = wrap(guard, behind)(Request(f"{_APP}/", "GET", Headers({"cookie": cookie})))

        assert response.body == b"None,None"


class _Receiver:
    def receive(self, request: Request) -> Response:
        return Response(404)


@pytest.mark.parametrize("receivers", [{"a": None}, {"/a": _Receiver()}, {"{x}": _Receiver()}])
def test_RouteConfiguration(receivers: Any) -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelRouteHandler(logout=None, receivers=receivers)  # type: ignore[arg-type]


def _hosted(status: int, calls: list[str]) -> ZitadelSessions:
    """The sessions of a server that answers each probe with the status."""

    def transport(request: Request, timeout: float) -> Response:
        calls.append(request.url)
        return answer({"session_id": "s", "project_id": "abc", "user_id": "ada"}, status)

    source = ZitadelHostedSession(
        project_id="abc", project_secret=ZitadelSecret("x"), transport=transport
    ).for_server("https://id.example.com", False)
    return ZitadelSessions(source=source)


def _visit(sessions: ZitadelSessions, path: str, cookie: str, guarded: bool = False) -> Response:
    """A page behind the middleware, and also behind a guard when asked."""

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        return Response(200, Headers(), b"page")

    handler: Any = page
    if guarded:
        parts = ZitadelGuardParts(
            sessions=sessions,
            dialect=ZitadelV4Dialect(),
            verifier=None,  # type: ignore[arg-type]
            permissions=ZitadelPermissions(),
            clock=ZitadelFixedClock(),
            login_path="/login",
        )
        inner = wrap(ZitadelLoginGuard(parts), page)

        def handler(request: Request, context: ZitadelGuardContext) -> Response:
            return inner(request)

    request = Request(f"{_APP}{path}", "GET", Headers({"cookie": f"{cookie}=tok"}))
    return ZitadelSessionMiddleware(sessions, ZitadelV4Dialect()).handle(request, handler)


def test_APublicPageRendersWithoutAVerdict() -> None:
    response = _visit(_hosted(500, []), "/", "__Host-zitadel_session_abc")
    assert (response.status, response.body) == (200, b"page")
    assert not response.headers.get_all("set-cookie")


@pytest.mark.parametrize(("status", "want"), [(200, 200), (401, 302), (500, 503)])
def test_AGuardBehindTheMiddlewareAsksOnce(status: int, want: int) -> None:
    calls: list[str] = []
    response = _visit(_hosted(status, calls), "/a", "__Host-zitadel_session_abc", guarded=True)
    if response.headers.get_all("set-cookie"):
        assert response.headers.get("cache-control") == "private, no-store"
    assert (response.status, len(calls)) == (want, 1)


def test_ACopiedSessionIsNotCached() -> None:
    response = _visit(_hosted(200, []), "/", "__Host-zitadel_session")
    assert len(response.headers.get_all("set-cookie")) == 1
    assert response.headers.get("cache-control") == "private, no-store"


@pytest.mark.parametrize(
    "path",
    [
        "/__nextgen/api/v1/x",
        "/.well-known/oauth-authorization-server/__nextgen/oauth/abc",
        "/auth/logout",
    ],
)
def test_TheProxiedCallsAreNotProbed(path: str) -> None:
    calls: list[str] = []
    _visit(_hosted(200, calls), path, "__Host-zitadel_session")
    assert not calls
