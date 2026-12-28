import pytest
import vectors
from helpers import LIFETIME, OWN, SHARED, Zitadel, browser, cookie_source, hosted, login, sealer

from zitadel_auth.config.config import ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.internal.text import parse_json
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.session.session import (
    ZitadelOpenedSession,
    ZitadelSessions,
    ZitadelUserSession,
    decode_session,
    encode_session,
)
from zitadel_auth.session.sources import (
    ZitadelCookieSession,
    ZitadelHostedSession,
    ZitadelMemoryStore,
    ZitadelStoredSession,
)

_COOKIE = vectors.load("cookie")
_HOSTED = vectors.load("hosted")
_RESOURCES = vectors.load("resources")


def _sealer(secret: str) -> ZitadelSealer:
    return ZitadelSealer([ZitadelSecret(secret)])


@pytest.mark.parametrize("case", _COOKIE["cases"])
def test_CookieVectors(case: dict) -> None:
    sealer = _sealer(_COOKIE["secret"])
    assert sealer.open(case["purpose"], case["sealed"]) == case["plaintext"]
    sealed = sealer.seal(case["purpose"], case["plaintext"])
    assert sealer.open(case["purpose"], sealed) == case["plaintext"]


def test_CookieVectorPayloadsAndChunks() -> None:
    sealer = _sealer(_COOKIE["secret"])
    for one in _COOKIE["payloads"]:
        plain = sealer.open(one["purpose"], one["sealed"])
        assert plain is not None
        assert parse_json(plain) == one["json"], one["purpose"]
    clock = vectors.Clock(_COOKIE["payloads"][0]["now"])
    source = ZitadelCookieSession(sealer=sealer, lifetime=ZitadelLifetime(3600, 3600), clock=clock)

    def user(size: int) -> ZitadelUserSession:
        return ZitadelUserSession(
            clock=clock,
            id="s1",
            user_id="ada",
            claims={"large": "x" * size},
            tokens=ZitadelTokenSet(access_token=ZitadelAccessToken("a"), expires_at=None),
            created_at=clock.now(),
            last_used=clock.now(),
        )

    cookies = source.save(user(2 * _COOKIE["chunkSize"]))
    assert len(cookies) >= 3
    name, value = cookies[0].split(";")[0].split("=", 1)
    assert name == "__Host-zitadel-session.1" and len(value) == _COOKIE["chunkSize"]
    with pytest.raises(ZitadelAuthError) as refused:
        source.save(user(_COOKIE["chunkSize"] * _COOKIE["maxChunks"]))
    assert refused.value.code == "session_too_large"


def test_ResourceVectorSession() -> None:
    sealer = _sealer(_RESOURCES["secret"])
    for one in _RESOURCES["payloads"]:
        plain = sealer.open(one["purpose"], one["sealed"])
        assert plain is not None
        assert parse_json(plain) == one["json"]
        if one["purpose"] == "session":
            session = decode_session(plain, vectors.Clock(one["now"]))
            assert session is not None
            assert parse_json(encode_session(session)) == {"claims": {}, **one["json"]}


def _hosted(status: int, body: object) -> ZitadelHostedSession:
    def transport(request: Request, timeout: float) -> Response:
        return vectors.json_response(body, status)

    source = ZitadelHostedSession(
        project_id="abc",
        project_secret=ZitadelSecret("secret"),
        transport=transport,
        clock=vectors.Clock(1_800_000_000),
    )
    return source.for_server("https://zitadel.example.com", False)


@pytest.mark.parametrize("case", _HOSTED["probe"], ids=lambda c: c["name"])
def test_ProbeVectors(case: dict) -> None:
    source = _hosted(case["status"], case["body"])
    own = "__Host-zitadel_session_abc"
    request = Request("https://app.example.com/", "GET", Headers({"cookie": f"{own}=tok"}))
    try:
        opened = source.probe(request)
    except ZitadelAuthError as error:
        assert error.code == "server_unavailable" and case["verdict"] == "undecided"
        return
    if opened.session is not None and opened.session.user_id == "ada":
        got = "live"
    elif opened.cookies and opened.cookies[0].startswith(f"{own}=; Path=/; Max-Age=0"):
        got = "refused"
    else:
        got = "anonymous"
    assert got == case["verdict"]


@pytest.mark.parametrize("case", _HOSTED["cookieNames"])
def test_CookieNameVectors(case: dict) -> None:
    source = ZitadelHostedSession(
        project_id=case["project"],
        project_secret=ZitadelSecret("secret"),
        transport=lambda request, timeout: Response(500),
    ).for_server("https://zitadel.example.com", not case["secure"])
    assert source.cookies() == (case["name"], case["shared"])


def _find(zitadel: Zitadel, name: str, token: str) -> ZitadelOpenedSession:
    sessions = ZitadelSessions(source=hosted(zitadel))
    return sessions.open(browser([f"{name}={token}"]))


def test_CookieRoundTrip() -> None:
    clock = vectors.Clock(10_000)
    source = cookie_source(clock)
    base = login(clock)
    stored = base.replace(
        resource_tokens={"https://api": base.tokens},
        requested_resources={"https://api": "287456"},
    )
    cookies = source.save(stored)
    first = cookies[0]
    assert first.startswith("__Host-zitadel-session=") and "access-old" not in first
    for flag in ("Secure", "HttpOnly", "Path=/"):
        assert flag in first
    session = source.load(browser(cookies))
    assert session is not None and session.user_id == "ada"
    assert session.requested_resources["https://api"] == "287456"
    assert session.access_token_for("https://api").reveal() == "access-old"
    with pytest.raises(ZitadelAuthError, match="login_required"):
        session.access_token_for("https://other")
    assert "access-old" not in f"{session!r} {session.tokens!r}"


def test_CookieChunksAndLimit() -> None:
    clock = vectors.Clock(10_000)
    source = cookie_source(clock)
    cookies = source.save(login(clock, claims={"x": "a" * 9000}))
    assert cookies[0].startswith("__Host-zitadel-session.1=")
    session = source.load(browser(cookies))
    assert session is not None and len(session.claims["x"]) == 9000
    # The cookie and every part, also parts of an earlier login.
    assert len(source.end(session)) == 10
    with pytest.raises(ZitadelAuthError, match="session_too_large"):
        source.save(login(clock, claims={"x": "a" * 40_000}))


@pytest.mark.parametrize("after", [3600, 5 * 3600])
def test_CookieEnds(after: int) -> None:
    clock = vectors.Clock(10_000)
    cookies = cookie_source(clock).save(login(clock))
    later = vectors.Clock(clock.now() + after)
    assert cookie_source(later).load(browser(cookies)) is None
    name, value = cookies[0].split(";")[0].split("=", 1)
    assert cookie_source(clock).load(browser([f"{name}=AQAB{value[4:]}"])) is None


def test_StoredSession() -> None:
    clock = vectors.Clock(10_000)
    store = ZitadelMemoryStore()
    source = ZitadelStoredSession(sealer=sealer(), lifetime=LIFETIME, store=store, clock=clock)
    cookies = source.save(login(clock))
    record = store.read("s1")
    assert record is not None and "access-old" not in record.data
    session = source.load(browser(cookies))
    assert session is not None
    store.delete_by_server_session("z1")
    assert source.load(browser(cookies)) is None
    with pytest.raises(ZitadelAuthError, match="login_required"):
        source.save(session)


def test_AHostedSessionNamesItsUser() -> None:
    opened = _find(Zitadel(), OWN, "tok")
    session = opened.session
    assert session is not None and not opened.cookies
    assert (session.user_id, session.identifier) == ("ada", "ada@example.com")
    assert (session.identifier_property, session.display) == ("email", "Ada")


def test_AServerThatIsNotReachedDecidesNothing() -> None:
    def transport(request: Request, timeout: float) -> Response:
        raise OSError("refused")

    with pytest.raises(ZitadelAuthError, match="server_unavailable"):
        ZitadelSessions(source=hosted(transport)).open(browser([f"{OWN}=tok"]))


def test_ASessionOfAnotherProjectIsAskedOnce() -> None:
    zitadel = Zitadel(403, {"code": "sess.project_mismatch"})
    sessions = ZitadelSessions(source=hosted(zitadel))
    for _ in range(3):
        opened = sessions.open(browser([f"{SHARED}=console"]))
        assert opened.session is None and not opened.cookies
    assert len(zitadel.calls) == 1


def test_ASharedSessionIsCopiedToTheCookieOfTheApplication() -> None:
    opened = _find(Zitadel(), SHARED, "tok")
    assert opened.session is not None and len(opened.cookies) == 1
    cookie = opened.cookies[0]
    assert cookie.startswith(f"{OWN}=tok;") and "Max-Age=0" not in cookie
    for flag in ("Max-Age=", "HttpOnly", "Secure", "Path=/", "SameSite=Lax"):
        assert flag in cookie
    assert "Domain" not in cookie


def test_OnlyARefusedSharedCookieIsCleared() -> None:
    opened = _find(Zitadel(401), SHARED, "dead")
    assert len(opened.cookies) == 1
    assert opened.cookies[0].startswith(f"{SHARED}=;") and "Max-Age=0" in opened.cookies[0]


@pytest.mark.parametrize(
    ("host", "proto", "trust", "want"),
    [
        ("localhost:3000", "", False, "zitadel_session_abc"),
        ("app.example.com", "", False, OWN),
        ("localhost:3000", "https", False, "zitadel_session_abc"),
        ("localhost:3000", "https", True, OWN),
    ],
)
def test_TheCookieNameFollowsTheRequest(host: str, proto: str, trust: bool, want: str) -> None:
    source = hosted(Zitadel(), per_request_origin=True, trust_forwarded_headers=trust)
    headers = Headers({"x-forwarded-proto": proto} if proto else {})
    assert source.cookies(Request(f"http://{host}/", "GET", headers))[0] == want


def test_SignOutEndsTheSessionWithItsCSRFToken() -> None:
    zitadel = Zitadel()
    cookies = hosted(zitadel).sign_out(browser([f"{OWN}=tok"]))
    assert len(cookies) == 1
    assert cookies[0].startswith(f"{OWN}=;") and "Max-Age=0" in cookies[0]
    assert "DELETE /api/v1/projects/abc/sessions/me" in zitadel.calls


@pytest.mark.parametrize(
    ("status", "body", "shared", "want"),
    [
        (200, None, "other", 2),
        (401, None, "other", 2),
        (403, {"code": "sess.project_mismatch"}, "other", 1),
        (500, None, "other", 1),
        # A JWT is not the server's to judge, so it stays.
        (401, None, "eyJhbGciOiJSUzI1NiJ9.e30.sig", 1),
    ],
)
def test_SignOutRetiresTheSharedSessionOfTheProject(
    status: int, body: object, shared: str, want: int
) -> None:
    source = hosted(Zitadel(status, body))
    cookies = source.sign_out(browser([f"{OWN}=tok", f"{SHARED}={shared}"]))
    assert len(cookies) == want


def test_AHostedSessionNeedsItsSettings() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelHostedSession(project_id="", project_secret=ZitadelSecret("x"), transport=Zitadel())
