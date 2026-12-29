from collections.abc import Callable
from urllib.parse import urlsplit

import pytest

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.proxy.proxy import ZitadelHostedProxy
from zitadel_auth.session.sources import ZitadelHostedSession

_VECTORS = {
    "description": "Hosted mode. The project is abc and the login page is /login unless a case says "
    "otherwise. Compare the query of a redirect as parameters, not as text.",
    "loginPaths": {
        "valid": ["/login", "/auth/sign-in", "/login/", "/login?lang=de", "/a.b/login"],
        "invalid": [
            "",
            "login",
            "//evil.example",
            "https://evil.example/login",
            "/\\evil.example",
            "/a//b",
            "/../admin",
            "/a/%2e%2e/b",
            "/./login",
            "/\tlogin",
            "/log\nin",
        ],
    },
    "signInOptions": {
        "valid": [
            {},
            {"accountName": "ada@example.com", "flowPurpose": "reauth", "teamId": "acme"},
            {"flowPurpose": "link_account"},
        ],
        "invalid": [
            {"flowPurpose": "other"},
            {
                "accountName": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
            },
            {"accountName": "a\x00b"},
            {"accountName": "a\u202eb"},
            {
                "teamId": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
            },
            {"teamId": "a\nb"},
        ],
    },
    "loginRedirects": [
        {
            "name": "next holds the path and the query",
            "loginPath": "/login",
            "request": "/reports?tab=open",
            "options": {},
            "path": "/login",
            "query": {"next": "/reports?tab=open"},
        },
        {
            "name": "sign-in options go beside next",
            "loginPath": "/login",
            "request": "/a",
            "options": {
                "accountName": "ada@example.com",
                "flowPurpose": "reauth",
                "teamId": "acme",
            },
            "path": "/login",
            "query": {
                "next": "/a",
                "account_name": "ada@example.com",
                "flow_purpose": "reauth",
                "team_id": "acme",
            },
        },
        {
            "name": "an earlier next is not nested",
            "loginPath": "/login",
            "request": "/a?next=%2Fb&x=1",
            "options": {},
            "path": "/login",
            "query": {"next": "/a?x=1"},
        },
        {
            "name": "the login path keeps its query but not its next",
            "loginPath": "/login?lang=de&next=%2Fz",
            "request": "/a",
            "options": {},
            "path": "/login",
            "query": {"lang": "de", "next": "/a"},
        },
    ],
    "pendingSignIn": {
        "pending": [
            "auth_request=1",
            "flow=abc",
            "flow=",
            "flow_purpose=profiling",
            "flow_purpose=reauth",
            "flow_purpose=link_account",
        ],
        "none": [
            "",
            "flow_purpose=login",
            "flow_purpose=register",
            "flow_purpose=recovery",
            "next=%2Fa",
        ],
    },
    "probe": [
        {
            "name": "live",
            "status": 200,
            "body": {
                "session_id": "s",
                "project_id": "abc",
                "user_id": "ada",
                "user": {
                    "identifier": "ada@example.com",
                    "identifier_property": "email",
                    "display": "Ada",
                },
            },
            "verdict": "live",
        },
        {
            "name": "unauthorized",
            "status": 401,
            "body": {"code": "auth.unauthorized"},
            "verdict": "refused",
        },
        {
            "name": "session not found",
            "status": 404,
            "body": {"code": "sess.not_found"},
            "verdict": "refused",
        },
        {
            "name": "route not found",
            "status": 404,
            "body": {"code": "req.not_found"},
            "verdict": "undecided",
        },
        {"name": "bare not found", "status": 404, "body": {}, "verdict": "undecided"},
        {
            "name": "another project",
            "status": 403,
            "body": {"code": "sess.project_mismatch"},
            "verdict": "anonymous",
        },
        {
            "name": "forbidden",
            "status": 403,
            "body": {"code": "auth.forbidden"},
            "verdict": "undecided",
        },
        {
            "name": "answer of another project",
            "status": 200,
            "body": {"session_id": "s", "project_id": "abcd", "user_id": "ada"},
            "verdict": "anonymous",
        },
        {
            "name": "no user",
            "status": 200,
            "body": {"session_id": "s", "project_id": "abc"},
            "verdict": "anonymous",
        },
        {"name": "not JSON", "status": 200, "body": "<html>", "verdict": "undecided"},
        {"name": "server error", "status": 500, "body": {}, "verdict": "undecided"},
        {"name": "rate limit", "status": 429, "body": {}, "verdict": "undecided"},
    ],
    "cookieNames": [
        {
            "project": "abc",
            "secure": True,
            "name": "__Host-zitadel_session_abc",
            "shared": "__Host-zitadel_session",
        },
        {
            "project": "abc",
            "secure": False,
            "name": "zitadel_session_abc",
            "shared": "zitadel_session",
        },
        {
            "project": "a b;c",
            "secure": True,
            "name": "__Host-zitadel_session_a%20b%3Bc",
            "shared": "__Host-zitadel_session",
        },
    ],
    "proxyPaths": {
        "forwarded": [
            "/__nextgen/api/v1/projects/abc/sessions/me",
            "/__nextgen/idp/google/callback",
            "/__nextgen/oauth/abc",
            "/__nextgen/oauth/abc/token",
            "/__nextgen/oauth/abc/.well-known/openid-configuration",
            "/__nextgen/.well-known/oauth-authorization-server/oauth/abc",
            "/__nextgen/.well-known/openid-configuration/oauth/abc",
            "/.well-known/oauth-authorization-server/__nextgen/oauth/abc",
        ],
        "refused": [
            "/__nextgen/oauth",
            "/__nextgen/oauth/abcd",
            "/__nextgen/oauth/abcd/token",
            "/__nextgen/oauth/ab",
            "/__nextgen/.well-known/oauth-authorization-server/oauth/abcd",
            "/__nextgen/.well-known/openid-configuration/oauth/abcd",
            "/__nextgen/.well-known/oauth-authorization-server/oauth",
            "/.well-known/oauth-authorization-server/__nextgen/oauth/abcd",
            "/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x",
            "/.well-known/oauth-authorization-server/__nextgen/oauth",
            "/__nextgen/%6Fauth/abc/token",
            "/__nextgen/oauth/abc/../abcd/token",
            "/__nextgen/oauth/abc%2F..%2Fabcd",
            "/__nextgen/admin",
        ],
    },
    "forwardedFor": [
        {
            "name": "not trusted",
            "trust": False,
            "peer": "192.0.2.1",
            "sent": "203.0.113.9",
            "forwarded": "192.0.2.1",
        },
        {
            "name": "trusted",
            "trust": True,
            "peer": "192.0.2.1",
            "sent": "203.0.113.9",
            "forwarded": "203.0.113.9, 192.0.2.1",
        },
        {
            "name": "trusted without a chain",
            "trust": True,
            "peer": "192.0.2.1",
            "sent": "",
            "forwarded": "192.0.2.1",
        },
    ],
    "meReads": {
        "profile": "/api/v1/projects/abc/users/me",
        "userSchema": "/api/v1/projects/abc/users/me/schema",
        "sessionDetails": "/api/v1/projects/abc/sessions/me",
        "sessions": "/api/v1/projects/abc/users/me/sessions",
        "passkeys": "/api/v1/projects/abc/users/me/passkeys",
        "identityLinks": "/api/v1/projects/abc/users/me/identity_links",
        "consents": "/api/v1/projects/abc/users/me/consents",
        "passwordState": "/api/v1/projects/abc/users/me/password",
        "accessTokens": "/api/v1/platform/users/me/personal_access_tokens",
        "teams": "/api/v1/projects/abc/users/me/teams",
    },
}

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


@pytest.mark.parametrize("path", _VECTORS["proxyPaths"]["forwarded"])
def test_passes_on(path: str) -> None:
    call, got = _world()
    assert call("GET", path).status == 200 and len(got) == 1


@pytest.mark.parametrize("path", _VECTORS["proxyPaths"]["refused"])
def test_answers_with_404_and_calls_nothing(path: str) -> None:
    call, got = _world()
    assert call("GET", path).status == 404 and not got


@pytest.mark.parametrize(
    "path", ["/other", "/__nextgen", "/__nextgen/api%2fv1/x", "/__nextgen/api/v1/%zz"]
)
def test_answers_with_404(path: str) -> None:
    call, got = _world()
    assert call("GET", path).status == 404 and not got


@pytest.mark.parametrize("case", _VECTORS["forwardedFor"], ids=lambda c: c["name"])
def test_sends_the_chain(case: dict) -> None:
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
    project: str = "abc",
) -> tuple[Callable[..., Response], list[Request]]:
    """A ZITADEL behind a proxy. ``reply`` answers for ZITADEL."""
    got: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        got.append(request)
        return reply(request) if reply else Response(200)

    hosted = ZitadelHostedSession(
        project_id=project, project_secret=ZitadelSecret("project-secret"), transport=transport
    ).for_server(_SERVER, False, per_request_origin=per_request, trust_forwarded_headers=trust)
    proxy = ZitadelHostedProxy(hosted=hosted, server=_SERVER, app=app, login_path=login_path)

    def call(
        method: str, target: str, headers: dict[str, str] | None = None, body: bytes = b"{}"
    ) -> Response:
        got.clear()
        url = f"http://app.internal{target}"
        return proxy.fetch(Request(url, method, Headers(headers or {}), body))

    return call, got


def _cookies(response: Response) -> dict[str, str]:
    return {c.split("=", 1)[0]: c for c in response.headers.get_all("set-cookie")}


def test_answers_as_zitadel_does() -> None:
    response = _custom()[0]("GET", "/__nextgen/oauth/abcd/token")
    assert response.headers.get("cache-control") == "no-store"
    assert b"no authorization server" in response.body


def test_asks_for_the_metadata_of_the_project() -> None:
    call, got = _custom()
    call("GET", "/.well-known/oauth-authorization-server/__nextgen/oauth/abc")
    assert urlsplit(got[0].url).path == "/.well-known/oauth-authorization-server/oauth/abc"


def test_replaces_what_the_caller_says() -> None:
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


def test_tells_zitadel_login() -> None:
    call, got = _custom()
    call("GET", _PROBE)
    assert got[0].headers.get("x-zitadel-login-path") == "/login"


@pytest.mark.parametrize(
    ("trust", "host", "proto"),
    [(False, "app.internal", "http"), (True, "app.example.com", "https")],
)
def test_reads_headers_that_are(trust: bool, host: str, proto: str) -> None:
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
def test_keeps_it_on(path: str) -> None:
    call, got = _custom()
    call("POST", path, {"authorization": "Bearer mine", "proxy-authorization": "Basic eA=="})
    assert got[0].headers.get("authorization") == "Bearer mine"
    assert got[0].headers.get("proxy-authorization") is None


def test_passes_no_cookie_or_header_that_must_not_reach_zitadel() -> None:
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


def test_renames_it_and_keeps_it_out_of_caches() -> None:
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


def test_leaves_the_answer_cacheable() -> None:
    headers = Headers({"cache-control": "public, max-age=60"})
    call = _custom(lambda request: Response(200, headers))[0]
    assert call("GET", "/__nextgen/api/v1/x").headers.get("cache-control") == "public, max-age=60"


def test_answers_502_and_copies_nothing() -> None:
    call = _custom(lambda request: Response(200, Headers(), b"x" * ((1 << 20) + 1)))[0]
    response = call("GET", _PROBE, {"cookie": f"{_SHARED}=tok"})
    assert (response.status, _cookies(response)) == (502, {})


def test_copies_the_session_and_passes_the_answer_on() -> None:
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
def test_handles(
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
def test_moves_the_redirect(to: str, want: str | None) -> None:
    call = _custom(lambda request: Response(200, Headers({"location": to})))[0]
    response = call("GET", "/__nextgen/idp/google/callback")
    assert response.headers.get("location") == want


def test_answers_502_after_the_time_limit() -> None:
    def reply(request: Request) -> Response:
        raise TimeoutError

    assert _custom(reply)[0]("GET", _PROBE).status == 502


@pytest.mark.parametrize(
    "path", ["/other", "/__nextgen", "/__nextgen/api%2fv1/x", "/__nextgen/api/v1/%zz"]
)
def test_OtherPathsAreAnsweredWith404(path: str) -> None:
    assert _custom()[0]("GET", path).status == 404


def test_adds_it_for_a_project_id_that_a_path_escapes() -> None:
    call, got = _custom(project="a b")
    call("POST", "/__nextgen/api/v1/projects/a%20b/sessions/exchange")
    assert got[0].headers.get("authorization") == "Bearer project-secret"


def test_answers_502_when_zitadel_cannot_be_reached_and_413_for_a_large_body() -> None:
    def reply(request: Request) -> Response:
        raise OSError("down")

    assert _custom(reply)[0]("GET", "/__nextgen/api/v1/x").status == 502
    big = b"x" * ((1 << 20) + 1)
    assert _custom()[0]("POST", "/__nextgen/api/v1/x", {}, big).status == 413
