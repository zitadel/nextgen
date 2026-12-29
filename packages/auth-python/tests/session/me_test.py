import json
from urllib.parse import urlsplit

import pytest
from helpers import OWN, Zitadel, browser, hosted

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.session.me import ZitadelMe
from zitadel_auth.session.sources import ZitadelHostedSession
from zitadel_auth.testkit.fakes import fake_user

_HOSTED_DATA = {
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

_READS = _HOSTED_DATA["meReads"]
_NAMES = {
    "profile": "profile",
    "userSchema": "user_schema",
    "sessionDetails": "session_details",
    "sessions": "sessions",
    "passkeys": "passkeys",
    "identityLinks": "identity_links",
    "consents": "consents",
    "passwordState": "password_state",
    "accessTokens": "access_tokens",
    "teams": "teams",
}


@pytest.mark.parametrize("name", list(_READS))
def test_ReadsTheMeVector(name: str) -> None:
    calls = []

    def transport(request: Request, timeout: float) -> Response:
        url = urlsplit(request.url)
        query = f"?{url.query}" if url.query else ""
        cookie = request.headers.get("cookie")
        calls.append(f"{request.method} {url.path}{query} {cookie}")
        body = {"session_id": "s", "project_id": "abc", "user_id": "ada"}
        return Response(200, Headers(), json.dumps(body).encode())

    hosted = ZitadelHostedSession(
        project_id="abc", project_secret=ZitadelSecret("x"), transport=transport
    ).for_server("https://zitadel.example.com", False)
    session = fake_user()
    me = hosted.me(session)
    assert me is not None
    assert getattr(me, _NAMES[name])()["user_id"] == "ada"
    token = session.tokens.access_token.reveal()
    assert calls == [f"GET {_READS[name]} __Host-zitadel_session={token}"]


def _me(zitadel: Zitadel) -> ZitadelMe:
    source = hosted(zitadel)
    session = source.load(browser([f"{OWN}=tok"]))
    zitadel.calls.clear()
    me = source.me(session)
    assert me is not None
    return me


def test_NamesTheOtherProjectInThePath() -> None:
    zitadel = Zitadel()
    _me(zitadel).sessions({"limit": "2", "project_id": "other"})
    assert zitadel.calls == ["GET /api/v1/projects/other/users/me/sessions?limit=2"]


@pytest.mark.parametrize(("status", "code"), [(401, "server_refused"), (502, "server_unavailable")])
def test_MapsTheStatusToItsErrorCode(status: int, code: str) -> None:
    zitadel = Zitadel()
    me = _me(zitadel)
    zitadel.status = status
    with pytest.raises(ZitadelAuthError, match=code):
        me.profile()


def test_HasNoReadsWithoutOne() -> None:
    assert hosted(Zitadel()).me(None) is None
