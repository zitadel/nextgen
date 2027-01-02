from __future__ import annotations

from typing import Any

import pytest
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ec
from helpers import answer, cookie_header, get

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.authorize.authorize import ZitadelAssurance
from zitadel_auth.config.config import ZitadelSignInOptions
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.dialect.dialect import ZitadelExpectation, ZitadelV4Dialect
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import ZitadelGuardContext, ZitadelProceed, wrap
from zitadel_auth.guard.guards import (
    ZitadelActorGuard,
    ZitadelAllGuards,
    ZitadelAssuranceGuard,
    ZitadelGuardParts,
    ZitadelGuards,
    ZitadelPermissionGuard,
    ZitadelProofRequirement,
)
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.jose.jose import ZitadelPemSigner
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.permission.permission import (
    ZitadelAction,
    ZitadelAnswer,
    ZitadelObjectRef,
    ZitadelPermissions,
    ZitadelRoleDecider,
    ZitadelScopeDecider,
)
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.proof.dpop import ZitadelDPoPChecker, ZitadelDPoPSender
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.resource.resource import ZitadelProtectedResource
from zitadel_auth.session.session import ZitadelSessions, ZitadelUserSession
from zitadel_auth.session.sources import ZitadelCookieSession, ZitadelHostedSession
from zitadel_auth.testkit.fakes import TEST_SECRET, ZitadelFakeUser, ZitadelFixedClock, fake_user
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_API = "https://orders.example.com"
_ANOTHER_SECRET = "another-secret-" * 3
_HOSTED = "__Host-zitadel_session_abc=tok"


def _parts(**given: Any) -> ZitadelGuardParts:
    values: dict[str, Any] = {
        "dialect": ZitadelV4Dialect(),
        "verifier": _Claimed({}),
        "permissions": ZitadelPermissions(),
        "clock": ZitadelFixedClock(),
    }
    return ZitadelGuardParts(**{**values, **given})


def _session_parts(**given: Any) -> ZitadelGuardParts:
    """The parts of an application that reads the cookie of a fake user."""
    from zitadel_auth.config.config import ZitadelLifetime
    from zitadel_auth.credential.sealer import ZitadelSealer
    from zitadel_auth.testkit.fakes import TEST_SECRET

    clock = ZitadelFixedClock()
    source = ZitadelCookieSession(
        sealer=ZitadelSealer([ZitadelSecret(TEST_SECRET)]),
        lifetime=ZitadelLifetime(3600, 86_400),
        clock=clock,
    )
    return _parts(sessions=ZitadelSessions(source=source, clock=clock), **given)


class _Claimed:
    """Accepts every token with the claims."""

    def __init__(self, claims: dict[str, Any]) -> None:
        self._claims = claims

    def verify(self, token: ZitadelAccessToken, expectation: Any) -> Any:
        return ZitadelV4Dialect().principal(self._claims, token)


def _challenge(response: Response) -> str:
    return "\n".join(response.headers.get_all("www-authenticate"))


def _serve(guard: Any, request: Request) -> Response:
    return wrap(guard, lambda r, c: Response(299))(request)


def _ada(method: str = "GET", path: str = "/admin", **fields: Any) -> Request:
    fields.setdefault("team", "acme")
    fields.setdefault("roles", ("admin",))
    return ZitadelFakeUser("ada", **fields).request(method, path)


_WRITES = (
    ("POST", "cross-site", "", 403),
    ("DELETE", "same-site", "", 403),
    ("PUT", "", "https://evil.example", 403),
    ("POST", "same-origin", "", 299),
    ("GET", "cross-site", "", 299),
    ("POST", "", "", 299),
)


def test_BuiltInGuards() -> None:
    guards = ZitadelGuards(_session_parts())
    admin = guards.role(ZitadelRole("admin"), team="acme")
    elsewhere = guards.role(ZitadelRole("admin"), team="other")
    strong = guards.step_up(ZitadelAssurance(mfa=True))
    reject = guards.reject()
    both = ZitadelAllGuards(guards.login(), admin)
    neither = ZitadelAllGuards(guards.login(), elsewhere)
    cases: list[tuple[str, Any, Request, int]] = [
        ("login", guards.login(), _ada(), 299),
        ("no session", guards.login(), get("/"), 401),
        ("role", admin, _ada(), 299),
        ("role elsewhere", elsewhere, _ada(), 403),
        ("reject", reject, _ada(), 299),
        ("reject no session", reject, get("/"), 401),
        ("step up", strong, _ada(), 401),
        ("all", both, _ada(), 299),
        ("all refuses", neither, _ada(), 403),
    ]
    for name, guard, request, status in cases:
        response = _serve(guard, request)
        assert response.status == status, name
        if name == "step up":
            assert response.headers.get("www-authenticate") == (
                'Bearer error="insufficient_user_authentication", acr_values="mfa"'
            )
    with pytest.raises(ZitadelAuthError):
        ZitadelAllGuards()
    with pytest.raises(ZitadelAuthError):
        guards.step_up(ZitadelAssurance(max_age_seconds=0))
    _a_principal_in_the_context_skips_no_guard()
    for write in _WRITES:
        _a_write_of_a_session(*write)


def _a_principal_in_the_context_skips_no_guard() -> None:
    parts = _session_parts()
    guards = ZitadelGuards(parts)
    admin = guards.role(ZitadelRole("admin"), team="acme")
    grace = ZitadelFakeUser("grace", team="acme")
    principal = ZitadelV4Dialect().principal(grace.claims())
    recent = ZitadelAssurance(max_age_seconds=360_000_000)
    over_role = ZitadelAssuranceGuard(admin, parts, recent)
    actor = ZitadelActorGuard(admin)
    login = guards.login()
    # What a session middleware put into the context never skips a guard.
    for guard in (
        admin,
        over_role,
        actor,
        ZitadelAllGuards(login, over_role),
        ZitadelAllGuards(login, actor),
    ):
        request = grace.request("GET", "/admin")
        result = guard.decide(request, ZitadelGuardContext(principal, None))
        assert result.kind == "refuse" and result.status == 403


def _a_write_of_a_session(method: str, site: str, origin: str, status: int) -> None:
    guards = ZitadelGuards(_session_parts())
    for guard in (guards.login(), guards.role(ZitadelRole("admin"), team="acme"), guards.reject()):
        request = _ada(method)
        if site:
            request.headers.set("sec-fetch-site", site)
        if origin:
            request.headers.set("origin", origin)
        assert _serve(guard, request).status == status


class _Actor:
    def __init__(self, actor: str | None) -> None:
        self._actor = actor

    def decide(self, request: Request, context: Any = None) -> Any:
        claims: dict[str, Any] = {"sub": "ada"}
        if self._actor:
            claims["act"] = {"sub": self._actor}
        return ZitadelProceed(ZitadelV4Dialect().principal(claims))


@pytest.mark.parametrize(
    ("actor", "allowed", "status"),
    [
        (None, (), 299),
        ("support", (), 403),
        ("support", ("support",), 299),
        ("eve", ("support",), 403),
    ],
)
def test_ActorGuard(actor: str | None, allowed: tuple[str, ...], status: int) -> None:
    guard = ZitadelActorGuard(_Actor(actor), allowed=allowed)
    assert _serve(guard, get("/")).status == status


def test_RecordsTheCodeOnTheSpanOfTheGuard() -> None:
    from zitadel_auth.guard.guard import decide
    from zitadel_auth.telemetry import telemetry

    seen: list[dict[str, Any]] = []
    original = telemetry.observe
    owner = ZitadelGuards(_session_parts()).role(ZitadelRole("owner"), team="acme")
    import contextlib

    from zitadel_auth.guard import guard as module

    @contextlib.contextmanager
    def record(name: str) -> Any:
        attributes: dict[str, Any] = {}
        seen.append(attributes)
        yield attributes

    module.observe = record  # type: ignore[assignment]
    try:
        decide(owner, _ada())
    finally:
        module.observe = original
    assert [one.get(telemetry.ZitadelAttributes.ERROR_CODE) for one in seen] == [
        "permission_missing"
    ]


class _Broken:
    answers = ("action",)

    def __init__(self, error: Exception) -> None:
        self._error = error

    def decide(self, questions: Any) -> list[ZitadelAnswer]:
        raise self._error


class _Decides:
    answers = ("action",)

    def __init__(self, allowed: bool) -> None:
        self._allowed = allowed

    def decide(self, questions: Any) -> list[ZitadelAnswer]:
        return [ZitadelAnswer(self._allowed) for _ in questions]


_ORDER = ZitadelObjectRef("order", "1")


@pytest.mark.parametrize(
    ("decider", "subject", "obj", "status"),
    [
        (None, "orders:read", None, 299),
        (None, "admin", None, 403),
        (_Decides(True), ZitadelAction("edit"), None, 299),
        (_Decides(False), ZitadelAction("edit"), None, 403),
        (_Broken(ZitadelAuthError("server_unavailable")), ZitadelAction("edit"), None, 503),
        (_Broken(RuntimeError("boom")), ZitadelAction("edit"), None, 403),
        (_Decides(True), ZitadelAction("edit"), _ORDER, 299),
    ],
)
def test_FollowsADeciderThatAnswers(decider: Any, subject: Any, obj: Any, status: int) -> None:
    if isinstance(subject, str):
        subject = ZitadelScope(subject)
    deciders = [*([decider] if decider else []), ZitadelRoleDecider(), ZitadelScopeDecider()]
    guards = ZitadelGuards(_session_parts(permissions=ZitadelPermissions(deciders)))
    guard = guards.permission(subject, obj)
    request = ZitadelFakeUser("ada", scopes=(ZitadelScope("orders:read"),), team="acme").request(
        "GET", "/"
    )
    assert _serve(guard, request).status == status
    _an_action_or_object_needs_a_decider()


def _an_action_or_object_needs_a_decider() -> None:
    guards = ZitadelGuards(_session_parts())
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        guards.permission(ZitadelAction("edit"))
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        guards.permission(ZitadelScope("a"), _ORDER)


def test_ARoleGuardNeedsATeam() -> None:
    # A role belongs to a team: without an active team, no role counts.
    claims = ZitadelFakeUser("ada", roles=("admin",)).claims()
    del claims["urn:zitadel:iam:user:resourceowner:id"]
    principal = ZitadelV4Dialect().principal(claims)
    assert principal.team is None

    class _Signed:
        def decide(self, request: Request, context: Any = None) -> Any:
            return ZitadelProceed(principal)

    guard = ZitadelPermissionGuard(_Signed(), ZitadelPermissions(), ZitadelRole("admin"))
    assert _serve(guard, get("/")).status == 403


def _hosted(status: int, **given: Any) -> ZitadelGuardParts:
    """The parts of the hosted mode. The server answers each probe with the status."""

    def transport(request: Request, timeout: float) -> Response:
        return answer({"session_id": "s", "project_id": "abc", "user_id": "ada"}, status)

    source = ZitadelHostedSession(
        project_id="abc", project_secret=ZitadelSecret("x"), transport=transport
    ).for_server("https://id.example.com", False)
    return _parts(sessions=ZitadelSessions(source=source), login_path="/login", **given)


def _decide(guard: Any, method: str, path: str) -> Response:
    headers = Headers({"accept": "text/html", "cookie": _HOSTED})
    return _serve(guard, Request(f"https://app.example.com{path}", method, headers))


def test_NamesTheCaller() -> None:
    request = Request("https://app.example.com/a", "GET", Headers({"cookie": _HOSTED}))
    result = ZitadelGuards(_hosted(200)).login().decide(request)
    assert result.kind == "proceed" and result.principal.id == "ada"


def test_KeepsTheRequestedPageAndClearsTheRefusedCookie() -> None:
    parts = _hosted(401, sign_in=ZitadelSignInOptions(team_id="acme"))
    response = _decide(ZitadelGuards(parts).login(), "GET", "/reports?tab=open")
    assert response.status == 302
    assert response.headers.get("location") == "/login?next=%2Freports%3Ftab%3Dopen&team_id=acme"
    # The refused cookie is cleared, and no cache keeps that answer.
    cookies = response.headers.get_all("set-cookie")
    assert len(cookies) == 1 and "Max-Age=0" in cookies[0]
    assert response.headers.get("cache-control") == "private, no-store"


def test_ReplacesThoseOfTheSettings() -> None:
    guards = ZitadelGuards(_hosted(401))
    guard = guards.login(sign_in=ZitadelSignInOptions(flow_purpose="reauth"))
    response = _decide(guard, "GET", "/a")
    assert response.headers.get("location") == "/login?flow_purpose=reauth&next=%2Fa"


def test_Answers401() -> None:
    assert _decide(ZitadelGuards(_hosted(401)).login(), "POST", "/a").status == 401


def test_Answers500InsteadOfALoop() -> None:
    assert _decide(ZitadelGuards(_hosted(401)).login(), "GET", "/login/").status == 500


def test_KeepsTheCookie() -> None:
    response = _decide(ZitadelGuards(_hosted(500)).login(), "GET", "/a")
    assert response.status == 503 and not response.headers.get_all("set-cookie")


@pytest.mark.parametrize(
    ("status", "code", "path", "to"),
    [
        (200, 302, "/login", "/home"),
        (401, 299, "/login", None),
        (500, 299, "/login", None),
        (200, 299, "/login?flow=1", None),
        (200, 299, "/login?auth_request=1", None),
        (200, 299, "/login?flow_purpose=reauth", None),
        (200, 302, "/login?flow_purpose=login", "/home"),
        (200, 500, "/home/", None),
    ],
)
def test_HandlesEachSignedOutCase(status: int, code: int, path: str, to: str | None) -> None:
    response = _decide(ZitadelGuards(_hosted(status)).signed_out("/home"), "GET", path)
    assert (response.status, response.headers.get("location")) == (code, to)


@pytest.mark.parametrize("status", [401, 500])
def test_PassesWithoutOneAfter401Or500(status: int) -> None:
    seen: list[ZitadelGuardContext] = []
    guard = ZitadelGuards(_hosted(status)).signed_out("/home")

    def page(request: Request, context: ZitadelGuardContext) -> Response:
        seen.append(context)
        return Response(200)

    headers = Headers({"cookie": _HOSTED})
    wrap(guard, page)(Request("https://app.example.com/login", "GET", headers))
    assert len(seen) == 1 and seen[0].principal is None
    session: ZitadelUserSession | None = seen[0].session
    assert session is None


def test_RefusesAnotherSite() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelGuards(_hosted(200)).signed_out("//evil.example")


class _Adding:
    def __init__(self, name: str, value: str) -> None:
        self._header = (name, value)

    def decide(self, request: Request, context: Any = None) -> Any:
        principal = ZitadelV4Dialect().principal({"sub": "ada"})
        return ZitadelProceed(principal, headers=Headers([self._header]))


def test_AddsTheHeadersOfBothGuards() -> None:
    guard = ZitadelAllGuards(_Adding("dpop-nonce", "n"), _Adding("x-other", "o"))
    response = _serve(guard, get("/"))
    assert response.headers.get("dpop-nonce") == "n"
    assert response.headers.get("x-other") == "o"


def _sender() -> ZitadelDPoPSender:
    pem = ec.generate_private_key(ec.SECP256R1()).private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    )
    return ZitadelDPoPSender(ZitadelPemSigner(pem.decode(), algorithm="ES256"))


def test_Answers429ToAUserWithTooManyUnexpiredProofs() -> None:
    sender = _sender()
    claims = {"sub": "ada", "auth_time": 1_700_000_000, "cnf": {"jkt": str(sender.thumbprint())}}
    checker = ZitadelDPoPChecker(ZitadelReplayGuard(ZitadelMemoryCache()), max_proofs_per_user=1)
    guard = ZitadelGuards(_parts(verifier=_Claimed(claims))).reject(
        expectation=ZitadelExpectation("https://id.example.com", (_API,)),
        proofs=ZitadelProofRequirement(_API, [checker]),
    )

    def signed() -> Request:
        out = sender.prove(Request(f"{_API}/orders"), ZitadelAccessToken("at"))
        return Request(f"{_API}/orders", "GET", out.headers)

    _serve(guard, signed())
    response = _serve(guard, signed())
    assert response.status == 429
    assert response.headers.get("retry-after") == "5"
    assert response.headers.get("www-authenticate") is None


def test_ARejectGuardChecksProofs() -> None:
    sender = _sender()
    claims = {"sub": "ada", "auth_time": 1_700_000_000, "cnf": {"jkt": str(sender.thumbprint())}}
    replay = ZitadelReplayGuard(ZitadelMemoryCache())
    checker = ZitadelDPoPChecker(replay)
    expect = ZitadelExpectation("https://id.example.com", (_API,))
    guards = ZitadelGuards(_parts(verifier=_Claimed(claims)))
    plain = guards.reject(expectation=expect)
    proven = guards.reject(expectation=expect, proofs=ZitadelProofRequirement(_API, [checker]))

    def signed() -> Request:
        out = sender.prove(Request(f"{_API}/orders"), ZitadelAccessToken("at"))
        return Request(f"{_API}/orders", "GET", out.headers)

    def bearer() -> Request:
        return Request(f"{_API}/orders", "GET", Headers({"authorization": "Bearer at"}))

    cases: list[tuple[str, Any, Request, int, str]] = [
        ("a proven token", proven, signed(), 299, ""),
        ("a bound token as bearer", proven, bearer(), 401, 'DPoP error="invalid_token"'),
        ("a bound bearer token", plain, bearer(), 401, 'Bearer error="invalid_token"'),
        ("DPoP without a checker", plain, signed(), 401, 'Bearer error="invalid_token"'),
        ("no token", proven, Request(f"{_API}/orders"), 401, "DPoP algs="),
    ]
    for name, guard, request, status, says in cases:
        response = _serve(guard, request)
        assert response.status == status, name
        assert says in (response.headers.get("www-authenticate") or ""), name

    # All checks a proof once and every guard runs.
    role = ZitadelPermissionGuard(proven, ZitadelPermissions(), ZitadelRole("admin"))
    services = guards.reject(callers=("service",), expectation=expect)
    for second, status in (
        (ZitadelActorGuard(proven), 299),
        (ZitadelActorGuard(role), 403),
        (ZitadelActorGuard(services), 403),
    ):
        assert _serve(ZitadelAllGuards(proven, second), signed()).status == status

    unbound = _Claimed({"sub": "ada", "auth_time": 1_700_000_000})
    lenient = ZitadelGuards(_parts(verifier=unbound)).reject(
        expectation=expect,
        proofs=ZitadelProofRequirement(_API, [ZitadelDPoPChecker(replay, allow_bearer=True)]),
    )
    strict = ZitadelGuards(_parts(verifier=unbound)).reject(
        expectation=expect, proofs=ZitadelProofRequirement(_API, [checker])
    )
    mixed = ZitadelAllGuards(lenient, ZitadelActorGuard(strict))
    assert _serve(mixed, bearer()).status == 401
    unproven = ZitadelAllGuards(_Adding("x-a", "b"), ZitadelActorGuard(proven))
    assert _serve(unproven, bearer()).status == 401

    for options in (
        {"proofs": ZitadelProofRequirement(_API, [checker])},
        {
            "expectation": expect,
            "proofs": ZitadelProofRequirement("http://orders.example.com", [checker]),
        },
        {"expectation": expect, "proofs": ZitadelProofRequirement(_API, [])},
        {"expectation": expect, "proofs": ZitadelProofRequirement(_API, [None])},  # type: ignore[list-item]
    ):
        with pytest.raises(ZitadelAuthError, match="config_invalid"):
            guards.reject(**options)  # type: ignore[arg-type]


def test_RefusesTheGuardOptionsThatItDoesNotUseOnEachKind() -> None:
    guards = ZitadelGuards(_session_parts())
    cases: list[tuple[str, Any]] = [
        ("signIn", lambda: guards.login(sign_in=ZitadelSignInOptions(flow_purpose="reauth"))),
        ("team", lambda: guards.permission(ZitadelScope("orders"), team="acme")),
        ("problemDetails", lambda: guards.role(ZitadelRole("admin"), problem_details=True)),
    ]
    for field, make in cases:
        with pytest.raises(ZitadelAuthError) as raised:
            make()
        assert (raised.value.code, raised.value.setting) == ("config_invalid", field)


class _Found:
    def __init__(self, parts: ZitadelGuardParts, principal: Any) -> None:
        self._parts = parts
        self._principal = principal

    def decide(self, request: Request, context: Any = None) -> Any:
        return ZitadelProceed(self._principal)


def test_AGuardOfAnotherInstanceDoesNotReuseTheCaller() -> None:
    principal = ZitadelV4Dialect().principal(ZitadelFakeUser("ada", roles=("admin",)).claims())
    first, second = _parts(), _parts()
    admin = ZitadelRole("admin")
    same = ZitadelAllGuards(_Found(first, principal), ZitadelGuards(first).role(admin))
    other = ZitadelAllGuards(_Found(first, principal), ZitadelGuards(second).role(admin))
    assert _serve(same, get("/")).status == 299
    assert _serve(other, get("/")).status != 299


_ADMIN = ZitadelRole("admin")


def _mixed(
    stored: ZitadelFakeUser | None = None, *, secret: str = TEST_SECRET, **claims: Any
) -> tuple[ZitadelAuth, ZitadelProtectedResource, str, str]:
    """An application with the cookie of one caller and the token of another."""
    issuer = ZitadelFakeIssuer()
    config = issuer.config(secrets=(ZitadelSecret(secret),))
    auth = ZitadelAuth(config, ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    user = stored or ZitadelFakeUser("ada", team="acme", roles=(_ADMIN,))
    session = fake_user(issuer.clock, user_id=user.name, team="acme", claims=user.claims())
    cookie = cookie_header(auth.sessions.save(session))
    token = issuer.token({"sub": "bob", "aud": [_API], "amr": ["pwd"], **claims})
    return auth, auth.resource(_API), cookie, f"Bearer {token}"


def _both(cookie: str, authorization: str) -> Request:
    headers = Headers({"cookie": cookie, "authorization": authorization})
    return Request("https://app.example.com/orders", "GET", headers)


def _named(guard: Any, request: Request) -> Response:
    def page(found: Request, context: Any) -> Response:
        return Response(200, Headers(), context.principal.id.encode())

    return wrap(guard, page)(request)


def test_RefusesATokenWithoutTheRoleNextToTheSessionOfAnAdmin() -> None:
    auth, resource, cookie, authorization = _mixed()
    chain = ZitadelAllGuards(resource.guard(), auth.guards.role(_ADMIN))
    assert _named(chain, _both(cookie, authorization)).status == 403


def test_RefusesStepUpOnTheTokenCallerNextToAStrongerSession() -> None:
    strong = ZitadelFakeUser("ada", team="acme", mfa=True)
    auth, resource, cookie, authorization = _mixed(strong)
    chain = ZitadelAllGuards(resource.guard(), auth.guards.step_up(ZitadelAssurance(mfa=True)))
    assert _named(chain, _both(cookie, authorization)).status == 401


def test_RefusesAnActorTokenNextToTheSessionOfACallerWithoutAnActor() -> None:
    auth, resource, cookie, authorization = _mixed(act={"sub": "eve"})
    chain = ZitadelAllGuards(resource.guard(), auth.guards.actor())
    assert _named(chain, _both(cookie, authorization)).status == 403


def test_ChecksTheTokenCallerNextToAWeakerSession() -> None:
    auth, resource, cookie, authorization = _mixed(amr=["mfa"])
    chain = ZitadelAllGuards(resource.guard(), auth.guards.step_up(ZitadelAssurance(mfa=True)))
    answer_ = _named(chain, _both(cookie, authorization))
    assert (answer_.status, answer_.body) == (200, b"bob")


def test_DoesNotUseTheSessionOfALoginGuardNextToAToken() -> None:
    auth, _, cookie, authorization = _mixed()
    cookie_only = Request("https://app.example.com/orders", "POST", Headers({"cookie": cookie}))
    assert _named(auth.guards.login(), cookie_only).status == 200
    assert _named(auth.guards.login(), _both(cookie, authorization)).status == 401


def test_DoesNotPassTheRoleOfAnotherInstanceOnTheTokenCaller() -> None:
    _, resource, _, authorization = _mixed()
    other, _, cookie, _ = _mixed()
    chain = ZitadelAllGuards(resource.guard(), other.guards.role(_ADMIN))
    assert _named(chain, _both(cookie, authorization)).status == 401


def test_RefusesStackedGuardsThatFindDifferentCallers() -> None:
    auth, resource, cookie, authorization = _mixed()
    inner = wrap(auth.guards.role(_ADMIN), lambda r, c: Response(200))
    outer = wrap(resource.guard(), lambda r, c: inner(r))
    assert outer(_both(cookie, authorization)).status == 401


def _bearer(token: str = "at") -> Request:
    return Request(f"{_API}/orders", "GET", Headers({"authorization": f"Bearer {token}"}))


def _bearer_claims() -> dict[str, Any]:
    return {"sub": "ada", "auth_time": 1_700_000_000, "amr": ["pwd"]}


def _expect() -> ZitadelExpectation:
    return ZitadelExpectation("https://id.example.com", (_API,))


def _issued() -> tuple[ZitadelFakeIssuer, ZitadelAuth]:
    issuer = ZitadelFakeIssuer()
    return issuer, ZitadelAuth(
        issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock)
    )


def test_LetsASessionThrough() -> None:
    guards = ZitadelGuards(_session_parts())
    assert _named(guards.login(), _ada()).body == b"ada"


def test_SendsAUserWithoutASessionToTheLogin() -> None:
    _, auth = _issued()
    response = _serve(auth.guards.login(), get("/admin"))
    assert response.status == 302
    assert "/authorize?" in (response.headers.get("location") or "")
    assert "zitadel-attempt" in response.headers.get_all("set-cookie")[0]


def test_Answers401OnAnAPIRoute() -> None:
    response = _serve(ZitadelGuards(_session_parts()).reject(), get("/"))
    assert response.status == 401
    assert response.headers.get("www-authenticate") == "Bearer"


def test_AcceptsASessionOnAnAPIRoute() -> None:
    assert _serve(ZitadelGuards(_session_parts()).reject(), _ada()).status == 299


def test_AcceptsAServiceTokenOnlyWhereServicesAreCallers() -> None:
    parts = _parts(verifier=_Claimed({"sub": "svc", "client_id": "svc"}))
    open_guard = ZitadelGuards(parts).reject(callers=("user", "service"), expectation=_expect())
    users = ZitadelGuards(parts).reject(expectation=_expect())
    assert _named(open_guard, _bearer()).body == b"svc"
    assert _serve(users, _bearer()).status == 403


def test_DoesNotLetAServiceCallerPassALoginGuardInsideAll() -> None:
    parts = _parts(verifier=_Claimed({"sub": "svc", "client_id": "svc"}))
    open_guard = ZitadelGuards(parts).reject(callers=("user", "service"), expectation=_expect())
    chain = ZitadelAllGuards(open_guard, ZitadelGuards(parts).login())
    assert _serve(chain, _bearer()).status != 200


def test_AnswersAnAPICallerWithAChallengeAfterTheGuardOfTheAPI() -> None:
    guards = ZitadelGuards(_parts(verifier=_Claimed(_bearer_claims())))
    api = guards.reject(expectation=_expect())
    response = _serve(guards.step_up(ZitadelAssurance(mfa=True), api), _bearer())
    assert 'error="insufficient_user_authentication"' in _challenge(response)


def test_LetsAStrongEnoughLoginPass() -> None:
    guards = ZitadelGuards(_session_parts())
    strong = _ada(mfa=True)
    assert _serve(guards.step_up(ZitadelAssurance(mfa=True)), strong).status == 299


def test_RefusesToBuildAStepUpWithAMaximumAgeOf0() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelGuards(_session_parts()).step_up(ZitadelAssurance(max_age_seconds=0))


def test_PassesARequestThatEveryGuardPasses() -> None:
    guards = ZitadelGuards(_session_parts())
    both = ZitadelAllGuards(guards.login(), guards.role(ZitadelRole("admin"), team="acme"))
    assert _serve(both, _ada()).status == 299


def test_StopsAtTheFirstGuardThatDoesNotProceed() -> None:
    guards = ZitadelGuards(_session_parts())
    refusing = guards.role(ZitadelRole("auditor"), team="acme")
    assert _serve(ZitadelAllGuards(refusing, guards.login()), _ada()).status == 403


def test_RefusesAnEmptyList() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelAllGuards()
    assert (raised.value.code, raised.value.setting) == ("config_invalid", "guards")


def test_NamesABadBearerTokenInTheChallenge() -> None:
    issuer, auth = _issued()
    guard = auth.guards.reject(expectation=ZitadelExpectation(issuer.issuer, (issuer.client_id,)))
    response = _serve(guard, _bearer("nonsense"))
    assert _challenge(response) == 'Bearer error="invalid_token"'


def test_AnswersAnAmbiguousBearerWith400() -> None:
    guard = ZitadelGuards(_parts()).reject(expectation=_expect())
    request = Request(f"{_API}/orders", "GET", Headers({"authorization": "Bearer a b"}))
    response = _serve(guard, request)
    assert response.status == 400
    assert response.headers.get("www-authenticate") == 'Bearer error="invalid_request"'


def test_ChecksTheCallerOfTheGuardBeforeIt() -> None:
    guards = ZitadelGuards(_parts(verifier=_Claimed(_bearer_claims())))
    chain = ZitadelAllGuards(
        guards.reject(expectation=_expect()), guards.step_up(ZitadelAssurance(mfa=True))
    )
    assert 'error="insufficient_user_authentication"' in _challenge(_serve(chain, _bearer()))


@pytest.mark.parametrize("kind", ["login", "step-up"])
def test_DoesNotSendAPOSTToTheLoginPage(kind: str) -> None:
    guards = ZitadelGuards(_session_parts())
    if kind == "login":
        assert _serve(guards.login(), Request(f"{_API}/admin", "POST")).status == 401
    else:
        assert _serve(guards.step_up(ZitadelAssurance(mfa=True)), _ada("POST")).status == 401


def test_RunsTheInnerGuardAlsoWithACallerThatAMiddlewareFound() -> None:
    guards = ZitadelGuards(_session_parts())
    principal = ZitadelV4Dialect().principal(ZitadelFakeUser("grace").claims())
    guard = guards.step_up(ZitadelAssurance(mfa=True), guards.role(ZitadelRole("admin")))
    result = guard.decide(get("/"), ZitadelGuardContext(principal, None))
    assert result.kind == "refuse"


def test_LetsALoginGuardInsideAllTakeTheCheckedTokenCaller() -> None:
    guards = ZitadelGuards(_parts(verifier=_Claimed(_bearer_claims())))
    chain = ZitadelAllGuards(guards.reject(expectation=_expect()), guards.actor())
    assert _serve(chain, _bearer()).status == 299


def test_AppliesTheCallersOfALaterAPIGuardToTheCheckedCaller() -> None:
    parts = _parts(verifier=_Claimed({"sub": "svc", "client_id": "svc"}))
    guards = ZitadelGuards(parts)
    both = guards.reject(callers=("user", "service"), expectation=_expect())
    users = guards.step_up(ZitadelAssurance(mfa=True), guards.reject(expectation=_expect()))
    response = _serve(ZitadelAllGuards(both, users), _bearer())
    assert response.status == 403
    assert response.headers.get("www-authenticate") is None


def test_GivesAGuardWithoutSessionsNoCallerOfASession() -> None:
    guards = ZitadelGuards(_session_parts())
    tokens_only = ZitadelGuards(_parts()).reject()
    step_up = guards.step_up(ZitadelAssurance(mfa=True), tokens_only)
    chain = ZitadelAllGuards(guards.login(), step_up)
    assert _serve(chain, _ada()).status == 401


def test_LetsATokenWriteFromAnotherSite() -> None:
    parts = _parts(verifier=_Claimed(_bearer_claims()))
    request = _bearer()
    request.headers.set("sec-fetch-site", "cross-site")
    guard = ZitadelGuards(parts).reject(expectation=_expect())
    post = Request(request.url, "POST", request.headers)
    assert _serve(guard, post).status == 299


def test_RefusesACallerThatActsForAnotherPerson() -> None:
    assert _serve(ZitadelActorGuard(_Actor("support")), get("/")).status == 403
    allowed = ZitadelActorGuard(_Actor("support"), allowed=("support",))
    assert _serve(allowed, get("/")).status == 299


def test_LetsACallerThatActsForNobodyPass() -> None:
    assert _serve(ZitadelActorGuard(_Actor(None)), get("/")).status == 299


def test_RefusesAnActorThatIsNotAllowed() -> None:
    guard = ZitadelActorGuard(_Actor("eve"), allowed=("support",))
    assert _serve(guard, get("/")).status == 403


def test_LooksAtTheNamedTeam() -> None:
    guards = ZitadelGuards(_session_parts())
    assert _serve(guards.role(ZitadelRole("admin"), team="other"), _ada()).status == 403


@pytest.mark.parametrize(("scope", "status"), [("orders:read", 299), ("admin", 403)])
def test_AnswersTheScopeWithItsStatus(scope: str, status: int) -> None:
    guards = ZitadelGuards(_session_parts())
    user = ZitadelFakeUser("ada", team="acme", scopes=(ZitadelScope("orders:read"),))
    assert _serve(guards.scope(ZitadelScope(scope)), user.request("GET", "/")).status == status


@pytest.mark.parametrize(("team", "roles", "status"), [("t", ("admin",), 299), ("other", (), 403)])
def test_AnswersARoleWithItsStatus(team: str, roles: tuple[str, ...], status: int) -> None:
    guards = ZitadelGuards(_session_parts())
    user = ZitadelFakeUser("ada", team=team, roles=tuple(ZitadelRole(one) for one in roles))
    assert _serve(guards.role(ZitadelRole("admin")), user.request("GET", "/")).status == status


def test_RefusesToBuildForAnActionWithoutADecider() -> None:
    guards = ZitadelGuards(_session_parts())
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        guards.permission(ZitadelAction("edit"))


def test_RefusesWrongOnes() -> None:
    guard = ZitadelGuards(_hosted(401)).login(sign_in=ZitadelSignInOptions(flow_purpose="other"))
    assert _decide(guard, "GET", "/a").status == 500


@pytest.mark.parametrize(
    "case", ["no expectation", "plain http", "no checker", "a missing checker"]
)
def test_RefusesToBuildWithAnInvalidProofRequirement(case: str) -> None:
    checker = ZitadelDPoPChecker(ZitadelReplayGuard(ZitadelMemoryCache()))
    options: dict[str, Any] = {
        "no expectation": {"proofs": ZitadelProofRequirement(_API, [checker])},
        "plain http": {
            "expectation": _expect(),
            "proofs": ZitadelProofRequirement("http://orders.example.com", [checker]),
        },
        "no checker": {"expectation": _expect(), "proofs": ZitadelProofRequirement(_API, [])},
        "a missing checker": {
            "expectation": _expect(),
            "proofs": ZitadelProofRequirement(_API, [None]),
        },
    }
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelGuards(_parts()).reject(**options[case])


def test_RefusesAResourceGuardThatFindsAnotherCallerThanTheSession() -> None:
    auth, resource, cookie, authorization = _mixed()
    chain = ZitadelAllGuards(auth.guards.login(), resource.guard())
    assert _named(chain, _both(cookie, authorization)).status == 401


def test_KeepsTheOptionsThatAGuardUses() -> None:
    guards = ZitadelGuards(_session_parts())
    guards.role(ZitadelRole("admin"), team="acme", callers=("user",))
    guards.reject(problem_details=True)


def test_RefusesARoleGuardOfAnAPIToRedirect() -> None:
    checker = ZitadelDPoPChecker(ZitadelReplayGuard(ZitadelMemoryCache()))
    guards = ZitadelGuards(_parts(verifier=_Claimed(_bearer_claims())))
    proofs = ZitadelProofRequirement(_API, [checker])
    guard = guards.scope(ZitadelScope("a"), expectation=_expect(), proofs=proofs)
    assert _serve(guard, _bearer()).status == 401


def test_DoesNotPassTheLoginOfAnotherInstanceOnTheCallerOfThisOne() -> None:
    auth, _, cookie, _ = _mixed()
    other, _, _, _ = _mixed(secret=_ANOTHER_SECRET)
    request = Request(f"{_API}/orders", "GET", Headers({"accept": "text/html", "cookie": cookie}))
    chain = ZitadelAllGuards(auth.guards.login(), other.guards.login())
    assert _named(chain, request).status == 302


def test_DoesNotPassTheRoleOfAnotherInstanceOnTheCallerOfThisOne() -> None:
    auth, _, cookie, _ = _mixed()
    other, _, _, _ = _mixed(secret=_ANOTHER_SECRET)
    request = Request(f"{_API}/orders", "GET", Headers({"cookie": cookie}))
    chain = ZitadelAllGuards(auth.guards.login(), other.guards.role(_ADMIN))
    assert _named(chain, request).status != 200


def test_DoesNotReuseTheCallerOfThisInstanceOnARejectGuardOfAnother() -> None:
    auth, _, cookie, _ = _mixed()
    other, _, _, _ = _mixed(secret=_ANOTHER_SECRET)
    request = Request(f"{_API}/orders", "GET", Headers({"cookie": cookie}))
    chain = ZitadelAllGuards(auth.guards.reject(), other.guards.reject())
    assert _named(chain, request).status == 401


def test_RefusesAGuardThatFindsAnotherCaller() -> None:
    first = ZitadelV4Dialect().principal({"sub": "a"})
    second = ZitadelV4Dialect().principal({"sub": "b"})
    chain = ZitadelAllGuards(_Found(_parts(), first), _Found(_parts(), second))
    assert _serve(chain, get("/")).status == 403


@pytest.mark.parametrize(
    ("method", "headers"),
    [
        ("GET", {"accept": "application/json"}),
        ("GET", {}),
        ("GET", {"accept": "*/*"}),
        ("GET", {"accept": "text/html", "authorization": "Bearer at"}),
        ("POST", {"accept": "text/html"}),
    ],
)
def test_AnswersA401WithAChallengeToARequestThatIsNoPageLoad(method: str, headers: dict) -> None:
    _, auth = _issued()
    request = Request("https://app.example.com/admin", method, Headers(headers))
    response = _serve(auth.guards.login(), request)
    assert response.status == 401
    assert (response.headers.get("www-authenticate") or "").startswith("Bearer")


def test_AnswersASignedOutRoleWithAChallengeNotALogin() -> None:
    _, auth = _issued()
    headers = Headers({"accept": "application/json"})
    request = Request("https://app.example.com/admin", "GET", headers)
    response = _serve(auth.guards.role(_ADMIN), request)
    assert response.status == 401
    assert (response.headers.get("www-authenticate") or "").startswith("Bearer")


def test_SendsAPageLoadThatAcceptsHtmlInAnyCaseToTheLogin() -> None:
    _, auth = _issued()
    request = Request("https://app.example.com/admin", "GET", Headers({"accept": "TEXT/HTML;q=1"}))
    assert _serve(auth.guards.login(), request).status == 302


def test_RefusesAnEmptyRoleName() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelGuards(_parts()).role(ZitadelRole(""))
