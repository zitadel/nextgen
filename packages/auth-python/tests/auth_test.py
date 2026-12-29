from __future__ import annotations

from collections.abc import Sequence
from typing import Any
from urllib.parse import urlsplit

import pytest
from helpers import APP, answer, code_of, cookie_header, get, post, query, world

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.authorize.authorize import ZitadelAssurance
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.credential.credential import ZitadelPublicCredential
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import ZitadelGuardContext, wrap
from zitadel_auth.identifier.identifier import ZitadelRole
from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.permission.permission import (
    ZitadelAction,
    ZitadelAnswer,
    ZitadelObjectRef,
    ZitadelQuestion,
)
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.testkit.fakes import ZitadelFakeUser
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer, fake_signer

_API = "https://orders.example.com"


def _app(**options: Any) -> tuple[Any, Any, Any]:
    """An application with a protected page, and a browser that logs in."""
    issuer, auth = world(**options)
    routes = auth.routes()
    orders = wrap(
        auth.guards.login(),
        lambda request, context: Response(
            200, Headers(), f"orders of {context.session.user_id}".encode()
        ),
    )

    def send(request: Request) -> Response:
        return routes(request) if request.path.startswith("/auth/") else orders(request)

    return issuer, auth, send


def _log_in(issuer: Any, send: Any) -> list[str]:
    start = send(get("/orders"))
    assert start.status == 302
    back = issuer(Request(start.headers.get("location"))).headers.get("location")
    cookie = cookie_header(start.headers.get_all("set-cookie"))
    done = send(Request(back, "GET", Headers({"cookie": cookie})))
    assert done.status == 303
    return done.headers.get_all("set-cookie")


def test_LoginAndLogoutThroughTheRoutes() -> None:
    issuer, _, send = _app()
    cookies = _log_in(issuer, send)
    assert send(get("/orders", cookies)).body == b"orders of user-1"
    out = send(post("/auth/logout", cookies=cookies))
    assert out.status == 303 and issuer.revoked
    location = out.headers.get("location")
    assert urlsplit(location).path == "/logout"
    state = query(location)["state"]
    after = out.headers.get_all("set-cookie")
    assert send(get(f"/auth/logout/callback?state={state}", after)).status == 303
    assert send(get("/orders", after)).status == 302


def test_CrossSiteLogoutIsRefused() -> None:
    _, _, send = _app()
    assert send(post("/auth/logout", headers={"sec-fetch-site": "cross-site"})).status == 403


def test_ProtectedAPI() -> None:
    issuer, auth, _ = _app()
    auth.ready()
    user = ZitadelFakeUser("ada", team="acme", roles=("admin",))
    issuer.log_in(user)
    token = ZitadelAccessToken(issuer.token({"aud": [_API]}))
    principal = auth.resource(_API).verify(token)
    assert auth.decide(principal, ZitadelRole("admin")).allowed
    with pytest.raises(ZitadelAuthError):
        auth.decide_all(principal, ZitadelAction("view"), [ZitadelObjectRef("d", "1")])
    assert auth.guards.step_up(ZitadelAssurance(mfa=True)) is not None


def _caller(issuer: Any, auth: Any) -> Any:
    issuer.log_in(ZitadelFakeUser("ada", team="acme", roles=("admin",)))
    token = ZitadelAccessToken(issuer.token({"aud": [_API]}))
    return auth.resource(_API).verify(token)


class _FirstObject:
    def decide(self, questions: Sequence[ZitadelQuestion]) -> list[ZitadelAnswer]:
        return [ZitadelAnswer(q.object is not None and q.object.id == "1") for q in questions]


def test_CanAnswersABoolean() -> None:
    issuer, auth, _ = _app()
    principal = _caller(issuer, auth)
    assert auth.can(principal, ZitadelRole("admin")) is True
    assert auth.can(principal, ZitadelRole("owner")) is False
    with pytest.raises(ZitadelAuthError):
        auth.can(principal, ZitadelAction("view"))


@pytest.mark.parametrize(("ids", "want"), [(("1",), True), (("1", "2"), False), ((), True)])
def test_CanAllIsTrueOnlyWhenEveryObjectIsAllowed(ids: tuple[str, ...], want: bool) -> None:
    issuer, auth, _ = _app(decider=_FirstObject())
    principal = _caller(issuer, auth)
    objects = [ZitadelObjectRef("d", one) for one in ids]
    assert auth.can_all(principal, ZitadelAction("view"), objects) is want


@pytest.mark.parametrize("case", ["issuer", "two credentials", "redirect"])
def test_Configuration(case: str) -> None:
    base = {"issuer": "https://id.example.com", "client_id": "app"}
    options = ZitadelAuthOptions()
    if case == "issuer":
        base["issuer"] = ""
    elif case == "two credentials":
        options = ZitadelAuthOptions(credential=ZitadelPublicCredential("app"))
    config: dict[str, Any] = dict(base)
    if case == "two credentials":
        config["client_secret"] = ZitadelSecret("x" * 32)
    if case == "redirect":
        config["redirect_url"] = "http://app.example.com/cb"
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelAuth(ZitadelAuthConfig(**config), options)
    # Nothing is read at start, and web login is not needed for an API.
    plain = ZitadelAuth(ZitadelAuthConfig(issuer="https://id.example.com", client_id="app"))
    assert plain.default_guard is not None
    assert code_of(lambda: plain.sessions) == "config_invalid"
    assert code_of(plain.middleware) == "config_invalid"


def test_AnApiNeedsNoClientIDButFailsAtTokenUse() -> None:
    _, auth = world({"client_id": None, "redirect_url": None, "secrets": None, "lifetime": None})
    assert auth.config.client_id is None and auth.resource("https://api.example.com")
    assert code_of(lambda: auth.service_token_source().token()) == "config_invalid"


def _hosted() -> tuple[ZitadelAuth, Any]:
    ended: list[bool] = []

    def transport(request: Request, timeout: float) -> Response:
        if "__Host-zitadel_session=tok" not in (request.headers.get("cookie") or "") or ended:
            return Response(401)
        if request.method == "DELETE":
            if request.headers.get("x-zitadel-csrf") == "c":
                ended.append(True)
            return Response(204)
        if urlsplit(request.url).path.endswith("/csrf"):
            return answer({"csrf_token": "c"})
        return answer({"session_id": "s", "project_id": "abc", "user_id": "ada"})

    config = ZitadelAuthConfig.from_env(
        {
            "ZITADEL_URL": "https://id.example.com",
            "ZITADEL_PROJECT_ID": "abc",
            "ZITADEL_PROJECT_SECRET": "s",
        }
    )
    auth = ZitadelAuth(config, ZitadelAuthOptions(transport=transport))
    routes = auth.routes()

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        me = auth.me(context.session)
        assert me is not None
        return answer(me.profile())

    orders = wrap(auth.guards.login(), page)

    def send(path: str, cookie: str = "", method: str = "GET") -> Response:
        headers = Headers({"sec-fetch-site": "same-origin"})
        if cookie:
            headers.set("cookie", f"__Host-zitadel_session_abc={cookie}")
        request = Request(f"{APP}{path}", method, headers)
        return orders(request) if path == "/orders" else routes(request)

    return auth, send


def test_HostedModeFromTheEnvironment() -> None:
    auth, send = _hosted()
    auth.ready()
    away = send("/orders", "other")
    assert away.headers.get("location") == "/login?next=%2Forders"
    page = send("/orders", "tok")
    assert page.status == 200 and b"ada" in page.body


@pytest.mark.parametrize(
    "path", ["/auth/login", "/auth/callback", "/auth/logout/callback", "/auth/backchannel-logout"]
)
def test_HostedModeHasNoOIDCRoutes(path: str) -> None:
    assert _hosted()[1](path).status == 404


def test_MeNeedsTheSessionOfTheRequest() -> None:
    assert _hosted()[0].me(None) is None


def test_AHostedLogoutEndsTheSessionThroughTheRoute() -> None:
    auth, send = _hosted()
    out = send("/auth/logout", "tok", "POST")
    assert (out.status, out.headers.get("location")) == (303, "/")
    assert len(out.headers.get_all("set-cookie")) == 1
    assert send("/orders", "tok").status == 302
    foreign = Request(f"{APP}/auth/logout", "POST", Headers({"origin": "https://evil.example"}))
    assert auth.routes()(foreign).status == 403


def test_AHostedStepUpRefuses() -> None:
    auth, _ = _hosted()
    guarded = wrap(
        auth.guards.step_up(ZitadelAssurance(mfa=True)), lambda request, context: Response(200)
    )
    headers = Headers({"cookie": "__Host-zitadel_session_abc=tok"})
    response = guarded(Request(f"{APP}/a", "GET", headers))
    assert response.status == 401 and response.headers.get("location") is None


def test_AHostedTeamSwitchGoesToTheLoginPage() -> None:
    auth, _ = _hosted()
    headers = Headers({"cookie": "__Host-zitadel_session_abc=tok"})
    session = auth.sessions.load(Request(f"{APP}/a", "GET", headers))
    assert session is not None
    with pytest.raises(ZitadelAuthError) as raised:
        auth.sessions.switch_team(session, "acme")
    assert str(raised.value.login_url) == f"{APP}/login?next=%2F&team_id=acme"


def test_AChangedKeysAddressIsFollowed() -> None:
    issuer = ZitadelFakeIssuer()
    other = fake_signer("b")
    moved: dict[str, Response] = {}

    def transport(request: Request, timeout: float) -> Response:
        path = urlsplit(request.url).path
        if path in moved:
            return moved[path]
        return issuer(request, timeout)

    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=transport, clock=issuer.clock))

    def claims() -> dict[str, Any]:
        now = int(issuer.clock.now())
        return {
            "iss": issuer.issuer,
            "sub": "ada",
            "client_id": "c",
            "jti": str(now),
            "aud": [_API],
            "iat": now,
            "exp": now + 300,
        }

    def verify(token: str) -> str | None:
        return code_of(lambda: auth.resource(_API).verify(ZitadelAccessToken(token)))

    def rotated() -> str:
        return ZitadelJwt(clock=issuer.clock).sign(claims(), other, {"typ": "at+jwt"})

    assert verify(issuer.token(claims())) is None
    moved["/.well-known/openid-configuration"] = answer(
        {
            "issuer": issuer.issuer,
            "token_endpoint": f"{issuer.issuer}/token",
            "jwks_uri": f"{issuer.issuer}/moved",
        }
    )
    moved["/moved"] = Response(500)
    issuer.clock.advance(3601)
    assert verify(rotated()) == "server_unavailable"
    assert verify(issuer.token(claims())) is None

    moved["/moved"] = answer({"keys": [{**other.public_key().jwk, "kid": "b"}]})
    issuer.clock.advance(31)
    assert verify(rotated()) is None
    assert verify(issuer.token(claims())) == "token_invalid"


def test_GivesItsCacheAndClockNotItsTransport() -> None:
    _, auth = world()
    assert auth.cache is auth.services.cache
    assert auth.clock is auth.services.clock
    assert not hasattr(auth, "transport")
    assert not hasattr(auth, "timeout")


def test_MakesNoCallWhenItIsBuilt() -> None:
    issuer, _ = world()
    assert issuer.requests == []


def test_ReadsMetadataThenKeysWhenAsked() -> None:
    issuer, auth = world()
    auth.ready()
    paths = [urlsplit(one.url).path for one in issuer.requests]
    assert paths == ["/.well-known/openid-configuration", "/keys"]


@pytest.mark.parametrize(
    "metadata",
    [
        ZitadelServerMetadata(
            issuer="https://other.example",
            token_endpoint="https://a/t",
            keys_url="https://a/k",
        ),
        ZitadelServerMetadata(issuer="https://issuer.example.com", token_endpoint="https://a/t"),
    ],
    ids=["another issuer with keys", "no keys and no signing keys"],
)
def test_RefusesHandWrittenMetadata(metadata: ZitadelServerMetadata) -> None:
    assert code_of(lambda: world(server_metadata=metadata)) == "config_invalid"


def test_RefusesConsentOriginsThatAreNotHTTPSOrigins() -> None:
    issuer = ZitadelFakeIssuer()
    options = ZitadelAuthOptions(consent_origins=["http://accounts.example.com"])
    with pytest.raises(ZitadelAuthError, match="consentOrigins"):
        ZitadelAuth(issuer.config(), options)


def test_DefaultGuardAnswers401WithoutWebSettings() -> None:
    _, auth = world({"redirect_url": None, "secrets": None, "lifetime": None})
    page = wrap(auth.default_guard, lambda request, context: Response(200))
    assert page(get("/orders")).status == 401


def test_DecideAllKeepsTheOrderOfTheAnswers() -> None:
    issuer, auth, _ = _app(decider=_FirstObject())
    principal = _caller(issuer, auth)
    objects = [ZitadelObjectRef("d", "2"), ZitadelObjectRef("d", "1")]
    answers = auth.decide_all(principal, ZitadelAction("view"), objects)
    assert [one.allowed for one in answers] == [False, True]
