from collections.abc import Callable
from urllib.parse import urlsplit

import pytest
import vectors

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.proxy.proxy import ZitadelHostedProxy
from zitadel_auth.session.sources import ZitadelHostedSession

_VECTORS = vectors.load("hosted")
_SERVER = "https://zitadel.example.com"


def _world(trust: bool = False, peer: str | None = None) -> tuple:
    got: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        got.append(request)
        return Response(200, Headers(), b"ok")

    hosted = ZitadelHostedSession(
        project_id="abc",
        project_secret=ZitadelSecret("project-secret"),
        transport=transport,
    ).for_server(_SERVER, False, trust_forwarded_headers=trust)
    proxy = ZitadelHostedProxy(
        hosted=hosted,
        server=_SERVER,
        app="https://app.example.com/auth/callback",
        client_address=lambda request: peer,
    )

    def call(method: str, path: str, headers: dict[str, str] | None = None) -> Response:
        got.clear()
        body = b"" if method == "GET" else b"{}"
        url = f"http://app.internal{path}"
        return proxy.fetch(Request(url, method, Headers(headers or {}), body))

    return call, got


def test_ProxyPathVectors() -> None:
    call, got = _world()
    for path in _VECTORS["proxyPaths"]["forwarded"]:
        assert call("GET", path).status == 200 and len(got) == 1, path
    for path in _VECTORS["proxyPaths"]["refused"]:
        assert call("GET", path).status == 404 and not got, path


@pytest.mark.parametrize("case", _VECTORS["forwardedFor"], ids=lambda c: c["name"])
def test_ForwardedForVectors(case: dict) -> None:
    call, got = _world(case["trust"], case["peer"])
    sent = {"x-forwarded-for": case["sent"]} if case["sent"] else {}
    call("GET", "/__nextgen/api/v1/projects/abc/sessions/me", sent)
    assert got[0].headers.get("x-forwarded-for") == case["forwarded"]


_EXCHANGE = "/__nextgen/api/v1/projects/abc/sessions/exchange"
_PROBE = "/__nextgen/api/v1/projects/abc/sessions/me"
_OWN = "__Host-zitadel_session_abc"
_SHARED = "__Host-zitadel_session"
_ANSWER = (
    b'{"session_id":"s","project_id":"abc","user_id":"ada","expires_at":"2100-01-01T00:00:00Z"}'
)


def _custom(
    reply: Callable[[Request], Response] | None = None,
    app: str | None = "https://app.example.com",
    trust: bool = False,
    per_request: bool = False,
    login_path: str | None = None,
) -> tuple[Callable[..., Response], list[Request]]:
    """A ZITADEL behind a proxy. ``reply`` answers for ZITADEL."""
    got: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        got.append(request)
        return reply(request) if reply else Response(200)

    hosted = ZitadelHostedSession(
        project_id="abc", project_secret=ZitadelSecret("project-secret"), transport=transport
    ).for_server(_SERVER, False, per_request_origin=per_request, trust_forwarded_headers=trust)
    proxy = ZitadelHostedProxy(hosted=hosted, server=_SERVER, app=app, login_path=login_path)

    def call(method: str, target: str, headers: dict[str, str] | None = None) -> Response:
        got.clear()
        url = f"http://app.internal{target}"
        return proxy.fetch(Request(url, method, Headers(headers or {}), b"{}"))

    return call, got


def _cookies(response: Response) -> dict[str, str]:
    return {c.split("=", 1)[0]: c for c in response.headers.get_all("set-cookie")}


def test_AnotherIssuerIsRefusedLikeTheServerRefusesIt() -> None:
    response = _custom()[0]("GET", "/__nextgen/oauth/abcd/token")
    assert response.headers.get("cache-control") == "no-store"
    assert b"no authorization server" in response.body


def test_TheMetadataOutsideTheReservedPathIsAsked() -> None:
    call, got = _custom()
    call("GET", "/.well-known/oauth-authorization-server/__nextgen/oauth/abc")
    assert urlsplit(got[0].url).path == "/.well-known/oauth-authorization-server/oauth/abc"


def test_TheServerIsToldHowItWasReached() -> None:
    call, got = _custom(login_path="/sign-in?lang=de")
    call(
        "GET",
        _PROBE,
        {
            "x-zitadel-login-path": "/evil",
            "x-forwarded-host": "evil.example",
            "x-zitadel-csrf": "c",
        },
    )
    sent = got[0].headers
    assert sent.get("x-zitadel-login-path") == "/sign-in"
    assert sent.get("x-forwarded-prefix") == "/__nextgen"
    assert sent.get("x-forwarded-host") == "app.example.com"
    assert sent.get("x-forwarded-proto") == "https"
    assert sent.get("x-zitadel-csrf") == "c"


def test_TheLoginPathIsSlashLoginByDefault() -> None:
    call, got = _custom()
    call("GET", _PROBE)
    assert got[0].headers.get("x-zitadel-login-path") == "/login"


@pytest.mark.parametrize(
    ("trust", "host", "proto"),
    [(False, "app.internal", "http"), (True, "app.example.com", "https")],
)
def test_WithoutAFixedAddressTheRequestNamesIt(trust: bool, host: str, proto: str) -> None:
    call, got = _custom(app=None, trust=trust, per_request=True)
    call("GET", _PROBE, {"x-forwarded-host": "app.example.com", "x-forwarded-proto": "https"})
    sent = got[0].headers
    assert (sent.get("x-forwarded-host"), sent.get("x-forwarded-proto")) == (host, proto)


@pytest.mark.parametrize(
    "headers",
    [{"sec-fetch-site": "same-origin"}, {"origin": "https://app.example.com"}, {}],
)
def test_TheExchangeGetsTheSecretOfTheProject(headers: dict[str, str]) -> None:
    call, got = _custom()
    call("POST", _EXCHANGE, headers)
    assert got[0].headers.get("authorization") == "Bearer project-secret"


@pytest.mark.parametrize(
    ("method", "path", "headers"),
    [
        ("POST", _EXCHANGE, {"sec-fetch-site": "cross-site"}),
        ("POST", _EXCHANGE, {"origin": "https://evil.example"}),
        ("GET", _EXCHANGE, {}),
        ("POST", _PROBE, {}),
        (
            "POST",
            "/__nextgen/api/v1/projects/abcd/sessions/exchange",
            {"sec-fetch-site": "same-origin"},
        ),
    ],
)
def test_OtherCallsDoNotGetTheSecret(method: str, path: str, headers: dict[str, str]) -> None:
    call, got = _custom()
    call(method, path, headers)
    assert got[0].headers.get("authorization") is None


@pytest.mark.parametrize("path", [_EXCHANGE, "/__nextgen/oauth/abc/token"])
def test_TheAuthorizationOfTheCallerPasses(path: str) -> None:
    call, got = _custom()
    call("POST", path, {"authorization": "Bearer mine", "proxy-authorization": "Basic eA=="})
    assert got[0].headers.get("authorization") == "Bearer mine"
    assert got[0].headers.get("proxy-authorization") is None


def test_OnlyTheOwnSessionCookieGoesUp() -> None:
    call, got = _custom()
    cookie = (
        f"{_OWN}=tok; {_SHARED}=planted; __Host-zitadel-session=lib; "
        "zitadel_session_x=1; app=1; __Host-_zsso=s"
    )
    call("POST", _EXCHANGE, {"connection": "X-Foo", "x-foo": "hop", "cookie": cookie})
    assert got[0].headers.get("x-foo") is None
    assert got[0].headers.get("cookie") == f"__Host-_zsso=s; {_SHARED}=tok"


@pytest.mark.parametrize(
    ("target", "want"),
    [(_PROBE, f"{_SHARED}=console"), ("/__nextgen/api/v1/projects/abc/users/me", None)],
)
def test_TheSharedCookieGoesUpWithTheSessionProbeOnly(target: str, want: str | None) -> None:
    call, got = _custom()
    call("GET", target, {"cookie": f"{_SHARED}=console"})
    assert got[0].headers.get("cookie") == want


def test_TheCookieOfTheServerBecomesTheOneOfTheApplication() -> None:
    headers = Headers(
        [
            ("set-cookie", f"{_SHARED}=new; Path=/x; Domain=id.example.com"),
            ("set-cookie", "zitadel_session_other=x"),
        ]
    )
    response = _custom(lambda request: Response(200, headers))[0]("POST", _EXCHANGE)
    cookies = _cookies(response)
    assert list(cookies) == [_OWN]
    cookie = cookies[_OWN]
    assert cookie.startswith(f"{_OWN}=new; Path=/;") and "Domain" not in cookie
    assert "HttpOnly" in cookie and "Secure" in cookie
    assert response.headers.get("cache-control") == "private, no-store"


def test_AnAnswerWithoutACookieKeepsItsCacheControl() -> None:
    headers = Headers({"cache-control": "public, max-age=60"})
    call = _custom(lambda request: Response(200, headers))[0]
    assert call("GET", "/__nextgen/api/v1/x").headers.get("cache-control") == "public, max-age=60"


def test_AProbedSharedSessionIsCopied() -> None:
    call = _custom(lambda request: Response(200, Headers(), _ANSWER))[0]
    response = call("GET", _PROBE, {"cookie": f"{_SHARED}=tok"})
    cookie = _cookies(response)[_OWN]
    assert cookie.startswith(f"{_OWN}=tok;") and "Max-Age=" in cookie
    assert response.body == _ANSWER
    assert response.headers.get("cache-control") == "private, no-store"


@pytest.mark.parametrize(
    ("method", "path", "project", "cleared", "revoked"),
    [
        ("POST", _EXCHANGE, "abc", True, False),
        ("DELETE", _PROBE, "abc", True, True),
        ("DELETE", _PROBE, "abcd", False, False),
    ],
)
def test_SigningInOrOutRetiresTheSharedSession(
    method: str, path: str, project: str, cleared: bool, revoked: bool
) -> None:
    def reply(request: Request) -> Response:
        if request.method == "POST":
            return Response(200, Headers({"set-cookie": f"{_SHARED}=new"}))
        if request.method == "DELETE":
            return Response(204)
        if request.url.endswith("/csrf"):
            return Response(200, Headers(), b'{"csrf_token":"c"}')
        return Response(200, Headers(), f'{{"project_id":"{project}","user_id":"ada"}}'.encode())

    call, got = _custom(reply)
    response = call(method, path, {"cookie": f"{_SHARED}=old"})
    cookie = _cookies(response).get(_SHARED)
    assert (cookie is not None and "Max-Age=0" in cookie) is cleared
    assert any(one.method == "DELETE" for one in got[1:]) is revoked


@pytest.mark.parametrize(
    ("to", "want"),
    [
        ("https://evil.example.com//x?a=1", "/x?a=1"),
        ("next?flow=1", "/__nextgen/idp/google/next?flow=1"),
        ("javascript:alert(1)", None),
        ("", None),
    ],
)
def test_ARedirectStaysOnTheApplication(to: str, want: str | None) -> None:
    call = _custom(lambda request: Response(200, Headers({"location": to})))[0]
    response = call("GET", "/__nextgen/idp/google/callback")
    assert response.headers.get("location") == want


def test_ASlowServerIsCutOff() -> None:
    def reply(request: Request) -> Response:
        raise TimeoutError

    assert _custom(reply)[0]("GET", _PROBE).status == 502
