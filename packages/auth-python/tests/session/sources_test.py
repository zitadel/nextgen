import re

import pytest
from helpers import (
    LIFETIME,
    LIVE,
    OWN,
    SHARED,
    Clock,
    Zitadel,
    browser,
    cookie_source,
    hosted,
    json_response,
    login,
    sealer,
)

from zitadel_auth.config.config import ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.internal.text import parse_json
from zitadel_auth.port.transport import Headers, Request, Response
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
    ZitadelUserSessionRecord,
    with_cookies,
)

_COOKIE = {
    "cases": [
        {
            "plaintext": '{"sub":"ada"}',
            "purpose": "session",
            "sealed": "AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66",
        },
        {
            "plaintext": "",
            "purpose": "attempt",
            "sealed": "AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo",
        },
    ],
    "secret": "0123456789abcdef0123456789abcdef",
    "names": {
        "session": "__Host-zitadel-session",
        "chunk": "__Host-zitadel-session.{1..9}",
        "attempt": "__Host-zitadel-attempt",
        "logout": "__Host-zitadel-logout",
    },
    "chunkSize": 4000,
    "maxChunks": 9,
    "loopbackDropsPrefix": True,
    "purposes": [
        "session",
        "session-id",
        "attempt",
        "logout",
        "renewal",
        "service-token",
        "mcp-question",
        "mcp-client",
        "dpop-nonce",
    ],
    "payloads": [
        {
            "name": "session",
            "purpose": "session",
            "now": 1700000000,
            "sealed": "AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV",
            "json": {
                "id": "s1",
                "user_id": "ada",
                "server_session_id": "z1",
                "team": "acme",
                "auth_time": 1700000000,
                "acr": "mfa",
                "amr": ["pwd", "mfa"],
                "claims": {"sub": "ada"},
                "tokens": {
                    "access_token": "access-1",
                    "expires_at": 1700003600,
                    "refresh_token": "refresh-1",
                    "id_token": "id-1",
                },
                "resources": {
                    "https://api.example.com": {
                        "access_token": "access-1",
                        "expires_at": 1700003600,
                        "refresh_token": "refresh-1",
                        "id_token": "id-1",
                    }
                },
                "created_at": 1700000000,
                "last_used": 1700000000,
            },
        },
        {
            "name": "login attempts",
            "purpose": "attempt",
            "now": 1700000000,
            "sealed": "ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX",
            "json": [
                {
                    "state": "state-1",
                    "nonce": "nonce-1",
                    "verifier": "verifier-1",
                    "return_to": "/home",
                    "scopes": ["openid", "offline_access"],
                    "created_at": 1700000000,
                    "team": "acme",
                    "assurance": {"mfa": True, "maxAgeSeconds": 300, "acrValues": ["mfa"]},
                }
            ],
        },
    ],
}

_HOSTED = {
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

_RESOURCES = {
    "audience": [
        {
            "accepted": True,
            "aud": ["287456"],
            "dialect": "v4",
            "name": "v4 with a project",
            "project": "287456",
            "resource": "https://payroll.example.com",
        },
        {
            "accepted": False,
            "aud": ["https://payroll.example.com"],
            "dialect": "v4",
            "name": "v4 with a project, only the resource",
            "project": "287456",
            "resource": "https://payroll.example.com",
        },
        {
            "accepted": True,
            "aud": ["https://payroll.example.com"],
            "dialect": "v4",
            "name": "v4 without a project",
            "resource": "https://payroll.example.com",
        },
        {
            "accepted": False,
            "aud": ["287456"],
            "dialect": "v4",
            "name": "v4 without a project, another audience",
            "resource": "https://payroll.example.com",
        },
        {
            "accepted": False,
            "aud": ["287456"],
            "dialect": "v5",
            "name": "v5 ignores the project",
            "project": "287456",
            "resource": "https://payroll.example.com",
        },
        {
            "accepted": False,
            "aud": ["https://payroll.example.com/"],
            "dialect": "v5",
            "name": "a slash is another address",
            "resource": "https://payroll.example.com",
        },
    ],
    "payloads": [
        {
            "json": {
                "id": "s1",
                "user_id": "ada",
                "tokens": {
                    "access_token": "access-1",
                    "expires_at": 1700003600,
                    "refresh_token": "refresh-1",
                },
                "resources": {
                    "https://api.example.com": {
                        "access_token": "access-2",
                        "expires_at": 1700003600,
                    },
                    "https://calendar.example.com": {},
                    "https://payroll.example.com": {"project": "287456"},
                },
                "created_at": 1700000000,
                "last_used": 1700000000,
            },
            "name": "session",
            "now": 1700000000,
            "purpose": "session",
            "sealed": "AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ",
        },
        {
            "json": [
                {
                    "state": "state-1",
                    "nonce": "nonce-1",
                    "verifier": "verifier-1",
                    "return_to": "/home",
                    "created_at": 1700000000,
                    "resources": ["https://calendar.example.com", "https://payroll.example.com"],
                    "projects": {"https://payroll.example.com": "287456"},
                }
            ],
            "name": "login attempts",
            "now": 1700000000,
            "purpose": "attempt",
            "sealed": "AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o",
        },
    ],
    "secret": "0123456789abcdef0123456789abcdef",
}


def _sealer(secret: str) -> ZitadelSealer:
    return ZitadelSealer([ZitadelSecret(secret)])


@pytest.mark.parametrize("case", _COOKIE["cases"])
def test_CookieVectors(case: dict) -> None:
    sealer = _sealer(_COOKIE["secret"])
    assert sealer.open(case["purpose"], case["sealed"]) == case["plaintext"]
    sealed = sealer.seal(case["purpose"], case["plaintext"])
    assert sealer.open(case["purpose"], sealed) == case["plaintext"]


def test_HoldsTheSharedClearFormAndChunks() -> None:
    sealer = _sealer(_COOKIE["secret"])
    for one in _COOKIE["payloads"]:
        plain = sealer.open(one["purpose"], one["sealed"])
        assert plain is not None
        assert parse_json(plain) == one["json"], one["purpose"]
    clock = Clock(_COOKIE["payloads"][0]["now"])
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


def test_KeepsEachEntryOfAnotherLibrary() -> None:
    sealer = _sealer(_RESOURCES["secret"])
    for one in _RESOURCES["payloads"]:
        plain = sealer.open(one["purpose"], one["sealed"])
        assert plain is not None
        assert parse_json(plain) == one["json"]
        if one["purpose"] == "session":
            session = decode_session(plain, Clock(one["now"]))
            assert session is not None
            assert parse_json(encode_session(session)) == {"claims": {}, **one["json"]}


def _hosted(status: int, body: object) -> ZitadelHostedSession:
    def transport(request: Request, timeout: float) -> Response:
        return json_response(body, status)

    source = ZitadelHostedSession(
        project_id="abc",
        project_secret=ZitadelSecret("secret"),
        transport=transport,
        clock=Clock(1_800_000_000),
    )
    return source.for_server("https://zitadel.example.com", False)


@pytest.mark.parametrize("case", _HOSTED["probe"], ids=lambda c: c["name"])
def test_JudgesEachProbeVector(case: dict) -> None:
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
def test_NamesTheCookiesOfProject(case: dict) -> None:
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
    clock = Clock(10_000)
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
    clock = Clock(10_000)
    source = cookie_source(clock)
    cookies = source.save(login(clock, claims={"x": "a" * 9000}))
    assert cookies[0].startswith("__Host-zitadel-session.1=")
    session = source.load(browser(cookies))
    assert session is not None and len(session.claims["x"]) == 9000
    # The cookie and every part, also parts of an earlier login.
    assert len(source.end(session)) == 10
    with pytest.raises(ZitadelAuthError, match="session_too_large"):
        source.save(login(clock, claims={"x": "a" * 40_000}))


def _short_cookie_source(clock: Clock) -> ZitadelCookieSession:
    return ZitadelCookieSession(sealer=sealer(), lifetime=ZitadelLifetime(600, 3600), clock=clock)


@pytest.mark.parametrize("after", [600, 3600, 5 * 3600])
def test_EndsAfterSecondsWithoutUse(after: int) -> None:
    clock = Clock(10_000)
    cookies = _short_cookie_source(clock).save(login(clock))
    later = Clock(clock.now() + after)
    assert _short_cookie_source(later).load(browser(cookies)) is None
    name, value = cookies[0].split(";")[0].split("=", 1)
    assert _short_cookie_source(clock).load(browser([f"{name}=AQAB{value[4:]}"])) is None


def test_KeepsOnlyTheIDInTheCookieAndNeverRevivesADeletedSession() -> None:
    clock = Clock(10_000)
    store = ZitadelMemoryStore()
    source = ZitadelStoredSession(sealer=sealer(), lifetime=LIFETIME, store=store, clock=clock)
    cookies = source.save(login(clock))
    record = store.read("s1")
    assert record is not None and "access-old" not in record.data
    assert len(cookies[0]) < 200
    session = source.load(browser(cookies))
    assert session is not None
    store.delete_by_server_session("z1")
    assert source.load(browser(cookies)) is None
    with pytest.raises(ZitadelAuthError, match="login_required"):
        source.save(session)


def _record(id: str, user_id: str) -> ZitadelUserSessionRecord:
    return ZitadelUserSessionRecord(
        id=id, user_id=user_id, data="sealed", expires_at=1_900_000_000.0
    )


def test_DropsTheOldestRecordOfAUserWhoHoldsOneHundred() -> None:
    store = ZitadelMemoryStore()
    for index in range(101):
        store.create(_record(f"s{index}", "ada"))
    assert store.read("s0") is None
    assert all(store.read(f"s{index}") is not None for index in range(1, 101))


def test_DropsTheOldestRecordOverallWhenTheStoreIsFull() -> None:
    store = ZitadelMemoryStore()
    for index in range(100_000):
        store.create(_record(f"s{index}", f"user{index}"))
    store.create(_record("newest", "newcomer"))
    assert store.read("s0") is None
    assert store.read("s1") is not None
    assert store.read("s99999") is not None
    assert store.read("newest") is not None


def test_ReadsTheIdentityOfTheUser() -> None:
    opened = _find(Zitadel(), OWN, "tok")
    session = opened.session
    assert session is not None and not opened.cookies
    assert (session.user_id, session.identifier) == ("ada", "ada@example.com")
    assert (session.identifier_property, session.display) == ("email", "Ada")
    assert session.access_token().reveal() == "tok"


def test_FailsWithoutACookieToSet() -> None:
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


def test_KeepsTheCookieUntilTheSessionEnds() -> None:
    opened = _find(Zitadel(), SHARED, "tok")
    assert opened.session is not None and len(opened.cookies) == 1
    cookie = opened.cookies[0]
    assert cookie.startswith(f"{OWN}=tok;") and "Max-Age=0" not in cookie
    for flag in ("Max-Age=", "HttpOnly", "Secure", "Path=/", "SameSite=Lax"):
        assert flag in cookie
    assert "Domain" not in cookie


def test_ClearsADeadCookieOfTheServer() -> None:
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
        ("127.0.0.2:3000", "", False, OWN),
    ],
)
def test_NamesTheCookieForTheRequest(host: str, proto: str, trust: bool, want: str) -> None:
    source = hosted(Zitadel(), per_request_origin=True, trust_forwarded_headers=trust)
    headers = Headers({"x-forwarded-proto": proto} if proto else {})
    assert source.cookies(Request(f"http://{host}/", "GET", headers))[0] == want


def test_EndsItAtZitadelAndClearsTheCookie() -> None:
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
def test_HandlesASharedSessionOfTheProject(
    status: int, body: object, shared: str, want: int
) -> None:
    source = hosted(Zitadel(status, body))
    cookies = source.sign_out(browser([f"{OWN}=tok", f"{SHARED}={shared}"]))
    assert len(cookies) == want


def test_NeedsTheProjectID() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelHostedSession(project_id="", project_secret=ZitadelSecret("x"), transport=Zitadel())


def test_SplitsALargeSessionAndClearsUnusedChunks() -> None:
    clock = Clock(10_000)
    source = cookie_source(clock)
    large = source.save(login(clock, claims={"x": "a" * 9000}))
    chunks = [one for one in large if re.search(r"session\.\d=[^;]", one)]
    session = source.load(browser(large))
    assert session is not None
    cleared = [one for one in source.save(session.replace(claims={})) if "Max-Age=0" in one]
    assert len(cleared) == len(chunks)


def test_HasNoPrefixOverHttp() -> None:
    clock = Clock(10_000)
    source = ZitadelCookieSession(sealer=sealer(), lifetime=LIFETIME, clock=clock, secure=False)
    cookies = source.save(login(clock))
    assert cookies[0].startswith("zitadel-session=") and "Secure" not in cookies[0]


def test_OpensTheSharedSessionCookie() -> None:
    payload = next(one for one in _COOKIE["payloads"] if one["purpose"] == "session")
    source = ZitadelCookieSession(
        sealer=_sealer(_COOKIE["secret"]), lifetime=LIFETIME, clock=Clock(payload["now"])
    )
    session = source.load(browser([f"__Host-zitadel-session={payload['sealed']}"]))
    assert session is not None
    assert (session.user_id, session.team) == ("ada", "acme")
    assert session.access_token().reveal() == "access-1"
    refresh = session.resource_tokens["https://api.example.com"].refresh_token
    assert refresh is not None and refresh.reveal() == "refresh-1"


def test_OffersTheIndexOfItsStore() -> None:
    source = ZitadelStoredSession(
        sealer=sealer(), lifetime=LIFETIME, store=ZitadelMemoryStore(), clock=Clock(10_000)
    )
    assert source.index is not None


def test_DeletesTheRecordAtTheEnd() -> None:
    clock = Clock(10_000)
    store = ZitadelMemoryStore()
    source = ZitadelStoredSession(sealer=sealer(), lifetime=LIFETIME, store=store, clock=clock)
    session = login(clock)
    source.save(session)
    source.end(session)
    assert store.read("s1") is None


def test_RemembersTheAnswerInEveryCopy() -> None:
    zitadel = Zitadel(403, {"code": "sess.project_mismatch"})
    source = hosted(zitadel)
    copy = source.for_server("https://id.example.com", False)
    for one in (source, copy, source):
        opened = ZitadelSessions(source=one).open(browser([f"{SHARED}=console"]))
        assert opened.session is None and not opened.cookies
    assert len(zitadel.calls) == 1


def test_IsACookieOfTheBrowserSessionWithoutAnEnd() -> None:
    body = {key: value for key, value in LIVE.items() if key != "expires_at"}
    opened = ZitadelSessions(source=hosted(Zitadel(200, body))).open(browser([f"{SHARED}=tok"]))
    assert len(opened.cookies) == 1
    cookie = opened.cookies[0]
    assert cookie.startswith(f"{OWN}=tok;") and "Max-Age" not in cookie
    for flag in ("HttpOnly", "Secure", "Path=/", "SameSite=Lax"):
        assert flag in cookie


def test_DoesTheSameForASessionThatItLoaded() -> None:
    zitadel = Zitadel()
    source = hosted(zitadel)
    session = source.load(browser([f"{OWN}=tok"]))
    assert session is not None
    cookies = source.end(session)
    assert cookies[0].startswith(f"{OWN}=;") and "Max-Age=0" in cookies[0]
    assert "DELETE /api/v1/projects/abc/sessions/me" in zitadel.calls


def test_NeedsTheSecretAndFetch() -> None:
    for options in ({"project_secret": None}, {"transport": None}):
        settings = {
            "project_id": "abc",
            "project_secret": ZitadelSecret("x"),
            "transport": Zitadel(),
            **options,
        }
        with pytest.raises(ZitadelAuthError, match="config_invalid"):
            ZitadelHostedSession(**settings)


def test_KeepsTheSessionInOneProtectedCookie() -> None:
    clock = Clock(10_000)
    source = _short_cookie_source(clock)
    cookies = source.save(login(clock))
    assert re.fullmatch(
        r"__Host-zitadel-session=[^;]+; Path=/; Max-Age=3600; HttpOnly; SameSite=Lax; Secure",
        cookies[0],
    )
    session = source.load(browser(cookies))
    assert session is not None and session.user_id == "ada"


def test_TreatsAChangedCookieAsNoSession() -> None:
    cookies = ["__Host-zitadel-session=abc"]
    assert cookie_source(Clock(10_000)).load(browser(cookies)) is None


def test_ClearsThePartsOfAnEarlierLogin() -> None:
    clock = Clock(10_000)
    source = cookie_source(clock)
    cookies = source.save(login(clock, claims={}))
    assert len([one for one in cookies if re.search(r"session\.\d=;", one)]) == 9
    loaded = source.load(browser(cookies))
    assert loaded is not None
    assert len(source.end(loaded)) == 10


def test_RefusesASessionThatIsTooLarge() -> None:
    clock = Clock(10_000)
    with pytest.raises(ZitadelAuthError, match="session_too_large"):
        cookie_source(clock).save(login(clock, claims={"x": "a" * 40_000}))


def test_RoundTripsTheSealedFormAndHidesTheTokensWhenPrinted() -> None:
    clock = Clock(10_000)
    session = login(clock)
    encoded = encode_session(session)
    assert encode_session(decode_session(encoded, clock)) == encoded
    assert "access-old" not in repr(session)
    assert decode_session("junk", clock) is None


def test_AddsEachCookie() -> None:
    response = with_cookies(Response(204, Headers()), ["a=1", "b=2"])
    assert response.headers.get_all("set-cookie") == ["a=1", "b=2"]
