from __future__ import annotations

from dataclasses import replace
from typing import Any

import pytest
from helpers import answer, code_of, get, log_in, post, query, world

import zitadel_auth.middleware as middleware_package
from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelRefreshToken, ZitadelSecret
from zitadel_auth.dialect.dialect import ZitadelExpectation, ZitadelPrincipal, ZitadelV4Dialect
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.guard.guard import ZitadelGuardContext, keep_caller, wrap
from zitadel_auth.guard.guards import ZitadelAllGuards, ZitadelGuardParts, ZitadelLoginGuard
from zitadel_auth.middleware.middleware import ZitadelRouteHandler, ZitadelSessionMiddleware
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.permission.permission import ZitadelPermissions
from zitadel_auth.port.transport import Headers, Request, Response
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


def test_names_no_caller_after_a_refused_renewal_of_an_expired_token() -> None:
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


def test_hands_the_caller_to_the_handler() -> None:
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

    assert middleware.handle(request, page).status == 403


def test_does_not_take_the_caller_of_this_one() -> None:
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


_API = "https://api.example.com"


class _Instances:
    def __init__(self) -> None:
        issuer = ZitadelFakeIssuer()
        options = ZitadelAuthOptions(transport=issuer, clock=issuer.clock)
        self.first = ZitadelAuth(issuer.config(), options)
        secrets = (ZitadelSecret("o" * 32),)
        self.second = ZitadelAuth(replace(issuer.config(), secrets=secrets), options)
        saved = self.first.sessions.save(fake_user(issuer.clock))
        cookie = "; ".join(one.split(";", 1)[0] for one in saved)
        token = issuer.token({"sub": "bob", "aud": [_API]})
        self.headers = {"cookie": cookie, "authorization": f"Bearer {token}"}

    def call(self, handler: Any) -> Response:
        response: Response = handler(Request(f"{_APP}/", "GET", Headers(self.headers)))
        return response


def _page(request: Request, context: ZitadelGuardContext) -> Response:
    return Response(200, Headers(), f"{context.principal},{context.session}".encode())


def _behind(middleware: ZitadelSessionMiddleware, next: Any = _page) -> Any:
    def handler(request: Request, context: ZitadelGuardContext) -> Response:
        return middleware.handle(request, next)

    return handler


class _Accepting:
    def __init__(self, user: str) -> None:
        self._user = user

    def verify(
        self, token: ZitadelAccessToken, expectation: ZitadelExpectation
    ) -> ZitadelPrincipal:
        return ZitadelPrincipal(kind="user", id=self._user)


def _who(request: Request, context: ZitadelGuardContext) -> Response:
    return Response(200, Headers(), (context.principal.id if context.principal else "").encode())


def test_refuses_two_instances_that_find_different_callers() -> None:
    issuer = ZitadelFakeIssuer()
    options = ZitadelAuthOptions(transport=issuer, clock=issuer.clock)
    ada = ZitadelAuth(issuer.config(), replace(options, token_verifier=_Accepting("ada")))
    bob = ZitadelAuth(issuer.config(), replace(options, token_verifier=_Accepting("bob")))
    inner = wrap(bob.resource(_API).guard(), _behind(bob.middleware()))
    outer = wrap(ada.resource(_API).guard(), lambda request, context: inner(request))
    request = Request(f"{_APP}/", "GET", Headers({"authorization": "Bearer token"}))

    assert outer(request).status == 403


def test_hands_the_handler_the_token_caller_next_to_a_session_of_another_user() -> None:
    found = _Instances()
    public = ZitadelSessionMiddleware(found.first.sessions, ZitadelV4Dialect())
    guarded = wrap(found.first.resource(_API).guard(), _behind(public, _who))

    response = found.call(guarded)

    assert (response.status, response.body) == (200, b"bob")


def test_does_not_expose_the_first_session_to_another_instance_behind_all_guards() -> None:
    found = _Instances()
    del found.headers["authorization"]
    signed_out = found.second.guards.signed_out("/home")
    guard = ZitadelAllGuards(signed_out, found.first.guards.login())

    response = found.call(wrap(guard, _behind(found.second.middleware())))

    assert response.body == b"None,None"


def test_refuses_a_bad_token_next_to_a_good_cookie_and_does_not_run_the_handler() -> None:
    found = _Instances()
    found.headers["authorization"] = "Bearer nonsense"
    reached: list[Request] = []

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        reached.append(request)
        return Response(200)

    session = _behind(found.first.middleware(), page)
    request = Request(f"{_APP}/", "POST", Headers(found.headers))

    assert wrap(found.first.guards.login(), session)(request).status == 401
    assert reached == []


class _Receiver:
    def receive(self, request: Request) -> Response:
        return Response(404)


@pytest.mark.parametrize("receivers", [{"a": None}, {"/a": _Receiver()}, {"{x}": _Receiver()}])
def test_refuses_a_receiver(receivers: Any) -> None:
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

    request = Request(
        f"{_APP}{path}", "GET", Headers({"accept": "text/html", "cookie": f"{cookie}=tok"})
    )
    return ZitadelSessionMiddleware(sessions, ZitadelV4Dialect()).handle(request, handler)


def test_keeps_the_cookie() -> None:
    response = _visit(_hosted(500, []), "/", "__Host-zitadel_session_abc")
    assert (response.status, response.body) == (200, b"page")
    assert not response.headers.get_all("set-cookie")


@pytest.mark.parametrize(("status", "want"), [(200, 200), (401, 302), (500, 503)])
def test_answers_of_the_server_with(status: int, want: int) -> None:
    calls: list[str] = []
    response = _visit(_hosted(status, calls), "/a", "__Host-zitadel_session_abc", guarded=True)
    if response.headers.get_all("set-cookie"):
        assert response.headers.get("cache-control") == "private, no-store"
    assert (response.status, len(calls)) == (want, 1)


@pytest.mark.parametrize("guarded", [False, True])
def test_sets_the_cookie_once_guarded(guarded: bool) -> None:
    response = _visit(_hosted(200, []), "/", "__Host-zitadel_session", guarded=guarded)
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
def test_asks_nothing_for(path: str) -> None:
    calls: list[str] = []
    _visit(_hosted(200, calls), path, "__Host-zitadel_session")
    assert not calls


def test_keeps_the_internal_parts_out_of_the_public_module() -> None:
    assert not hasattr(middleware_package, "ZitadelRouteHandler")


def test_passes_the_login_hint_on() -> None:
    _, auth = world()
    start = auth.routes()(get("/auth/login?login_hint=a@b.c"))
    assert query(start.headers.get("location"))["login_hint"] == "a@b.c"


def test_logs_out_on_post_from_its_own_origin_only() -> None:
    issuer, auth = world()
    issuer.log_in(ZitadelFakeUser("ada"))
    cookies = log_in(issuer, auth).cookies
    routes = auth.routes()
    foreign = post("/auth/logout", cookies=cookies, headers={"origin": "https://evil.example"})
    assert routes(foreign).status == 403
    assert routes(post("/auth/logout", cookies=cookies)).status == 303
    assert routes(get("/auth/logout", cookies)).status == 404


def test_refuses_a_logout_of_another_site_of_the_same_domain() -> None:
    _, auth = world()
    same_site = post("/auth/logout", headers={"sec-fetch-site": "same-site"})
    assert auth.routes()(same_site).status == 403


def test_starts_a_login_for_the_named_team() -> None:
    _, auth = world()
    start = auth.routes()(get("/auth/login?team=t9"))
    assert "urn:zitadel:iam:org:id:t9" in query(start.headers.get("location"))["scope"].split(" ")


def test_starts_a_login_for_the_named_resource() -> None:
    _, auth = world()
    start = auth.routes()(get("/auth/login?resource=https%3A%2F%2Fapi.example.com"))
    assert query(start.headers.get("location"))["resource"] == "https://api.example.com"


def test_maps_a_bad_resource_to_400() -> None:
    _, auth = world()
    assert auth.routes()(get("/auth/login?resource=nope")).status == 400


def test_answers_a_refused_login_with_403() -> None:
    _, auth = world()
    routes = auth.routes()
    start = routes(get("/auth/login"))
    state = query(start.headers.get("location"))["state"]
    back = f"/auth/callback?error=access_denied&state={state}"
    refused = routes(get(back, start.headers.get_all("set-cookie")))
    assert refused.status == 403


def test_runs_the_handler_once_and_lets_its_errors_through() -> None:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    cookie = "; ".join(one.split(";", 1)[0] for one in auth.sessions.save(fake_user(issuer.clock)))
    calls: list[str] = []

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        calls.append("page")
        raise ZitadelAuthError("renewal_refused")

    request = Request(f"{_APP}/", "GET", Headers({"cookie": cookie}))
    assert code_of(lambda: auth.middleware().handle(request, page)) == "renewal_refused"
    assert calls == ["page"]


def test_does_not_use_the_cookie_of_a_login_guard_next_to_a_valid_token() -> None:
    issuer, auth = world()
    cookie = "; ".join(one.split(";", 1)[0] for one in auth.sessions.save(fake_user(issuer.clock)))
    token = issuer.token({"sub": "bob", "aud": [issuer.client_id]})
    calls: list[str] = []

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        calls.append("page")
        return Response(200)

    headers = Headers({"cookie": cookie, "authorization": f"Bearer {token}"})
    wrap(auth.guards.login(), page)(Request(f"{_APP}/orders", "GET", headers))
    assert calls == []


def test_does_not_run_the_handler_behind_the_session_middleware_of_another_instance() -> None:
    issuer = ZitadelFakeIssuer()
    options = ZitadelAuthOptions(transport=issuer, clock=issuer.clock)
    auth = ZitadelAuth(issuer.config(), options)
    other = ZitadelAuth(replace(issuer.config(), secrets=(ZitadelSecret("o" * 32),)), options)
    cookie = "; ".join(one.split(";", 1)[0] for one in auth.sessions.save(fake_user(issuer.clock)))
    calls: list[str] = []

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        calls.append("page")
        return Response(200)

    guarded = wrap(other.guards.login(), page)

    def resource(request: Request, context: ZitadelGuardContext) -> Response:
        return guarded(request)

    def behind(request: Request, context: ZitadelGuardContext) -> Response:
        return other.middleware().handle(request, resource)

    wrap(auth.guards.login(), behind)(Request(f"{_APP}/", "GET", Headers({"cookie": cookie})))
    assert calls == []


def test_starts_and_finishes_a_login() -> None:
    issuer, auth = world()
    routes = auth.routes()
    start = routes(get("/auth/login?return_to=/orders"))
    assert start.status == 302
    back = issuer(Request(start.headers.get("location") or "")).headers.get("location") or ""
    done = routes(get(back.removeprefix(_APP), start.headers.get_all("set-cookie")))
    assert done.status == 303 and done.headers.get("location") == "/orders"


def test_maps_a_bad_callback_to_400() -> None:
    _, auth = world()
    assert auth.routes()(get("/auth/callback?state=x")).status == 400


def test_hands_the_session_to_the_handler() -> None:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    cookie = "; ".join(one.split(";", 1)[0] for one in auth.sessions.save(fake_user(issuer.clock)))
    seen: list[Any] = []

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        seen.append(context.session)
        return Response(200, Headers(), b"page")

    auth.middleware().handle(Request(f"{_APP}/", "GET", Headers({"cookie": cookie})), page)
    assert seen[0] is not None and seen[0].user_id == "user-1"


def test_runs_an_unsafe_request_of_another_site_without_the_session_or_the_user() -> None:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    cookie = "; ".join(one.split(";", 1)[0] for one in auth.sessions.save(fake_user(issuer.clock)))
    seen: list[Any] = []

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        seen.append((context.principal, context.session))
        return Response(200, Headers(), b"page")

    request = Request(
        f"{_APP}/", "POST", Headers({"cookie": cookie, "sec-fetch-site": "cross-site"})
    )
    assert auth.middleware().handle(request, page).status == 200
    assert seen == [(None, None)]


def test_passes_a_request_without_a_session_on() -> None:
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    seen: list[Any] = []

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        seen.append(context.session)
        return Response(200, Headers(), b"page")

    assert auth.middleware().handle(get("/"), page).status == 200
    assert seen == [None]
