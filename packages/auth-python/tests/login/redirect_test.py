from urllib.parse import parse_qs, parse_qsl, urlsplit

import pytest
from helpers import Clock

from zitadel_auth.config.config import ZitadelSignInOptions
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.internal.text import parse_json
from zitadel_auth.login.redirect import (
    ZitadelAttemptCookie,
    ZitadelLoginAttempt,
    ZitadelReturnTo,
    login_page_url,
    pending_sign_in,
)
from zitadel_auth.port.transport import Headers, Request

_RETURN = {
    "origin": "https://app.example.com/auth/callback",
    "safe": [
        {"value": "/", "path": "/"},
        {"value": "/orders", "path": "/orders"},
        {"value": "/orders?page=2#top", "path": "/orders"},
        {"value": "https://app.example.com/orders", "path": "/orders"},
    ],
    "refused": [
        "",
        "orders",
        "https://evil.example.com/",
        "//evil.com",
        "/\\evil.com",
        "\\\\evil.com",
        "/%5Cevil.com",
        "/\tevil.com",
        "/\n/evil.com",
        " /orders",
        "https://user@app.example.com/",
        "javascript:alert(1)",
        "http://app.example.com/orders",
        "/%2F%2Fevil.com",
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

_COOKIE_DATA = {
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

_RESOURCES_DATA = {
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


def _options(values: dict) -> ZitadelSignInOptions:
    return ZitadelSignInOptions(
        account_name=values.get("accountName", ""),
        flow_purpose=values.get("flowPurpose", ""),
        team_id=values.get("teamId", ""),
    )


def test_ReturnToVectors() -> None:
    origin = _RETURN["origin"]
    for one in _RETURN["safe"]:
        found = ZitadelReturnTo.resolve(one["value"], origin, "/fallback")
        assert urlsplit(found).path == one["path"]
    for value in _RETURN["refused"]:
        assert ZitadelReturnTo.resolve(value, origin, "/fallback") == "/fallback", value


@pytest.mark.parametrize("case", _HOSTED["loginRedirects"], ids=lambda c: c["name"])
def test_LoginPageVectors(case: dict) -> None:
    found = urlsplit(
        login_page_url(
            case["loginPath"],
            "https://app.example.com" + case["request"],
            _options(case["options"]),
        )
    )
    assert found.path == case["path"]
    assert dict(parse_qsl(found.query)) == case["query"]


def test_PendingSignInVectors() -> None:
    for query in _HOSTED["pendingSignIn"]["pending"]:
        assert pending_sign_in(parse_qs(query, keep_blank_values=True)), query
    for query in _HOSTED["pendingSignIn"]["none"]:
        assert not pending_sign_in(parse_qs(query, keep_blank_values=True)), query


def test_AttemptVectors() -> None:
    cookie = _COOKIE_DATA
    sealer = ZitadelSealer([ZitadelSecret(cookie["secret"])])
    for file in (cookie, _RESOURCES_DATA):
        for one in file["payloads"]:
            if one["purpose"] != "attempt":
                continue
            plain = sealer.open("attempt", one["sealed"])
            assert plain is not None
            wire = parse_json(plain)
            assert [ZitadelLoginAttempt.from_wire(a).to_wire() for a in wire] == one["json"]


@pytest.mark.parametrize(
    ("value", "want"),
    [
        ("/orders?x=1#y", "/orders?x=1#y"),
        ("https://app.example.com/a", "/a"),
        ("https://evil.example.com/a", None),
        ("http://app.example.com/a", None),
        ("//evil.example.com", None),
        ("/\\evil.example.com", None),
        ("/%2F%2Fevil", None),
        ("javascript:alert(1)", None),
        ("/a\n", None),
        (" /a", None),
        ("orders", None),
        ("", None),
        ("https://u@app.example.com/a", None),
        ("https://app.example.com//evil", None),
    ],
)
def test_ParseReturnTo(value: str, want: str | None) -> None:
    origin = "https://app.example.com/auth/callback"
    assert ZitadelReturnTo.resolve(value, origin, "/fallback") == (want or "/fallback")


def test_AttemptCookie() -> None:
    clock = Clock(1000)
    jar = ZitadelAttemptCookie(ZitadelSealer([ZitadelSecret("s" * 32)]), clock)
    attempts = [
        ZitadelLoginAttempt(state=letter, nonce="n", verifier="v", return_to="/", created_at=1000)
        for letter in "abcdefg"
    ]
    cookie = jar.write(attempts)
    assert cookie.startswith("__Host-zitadel") and "Secure" in cookie and "HttpOnly" in cookie
    sent = Request("https://app.example.com/", "GET", Headers({"cookie": cookie.split(";")[0]}))
    assert [one.state for one in jar.read(sent)] == list("cdefg")
    clock.time += 11 * 60
    assert jar.read(sent) == []
    assert "Max-Age=0" in jar.write([])


def test_ResourceVectorAttempt() -> None:
    resources = _RESOURCES_DATA
    sealer = ZitadelSealer([ZitadelSecret(resources["secret"])])
    one = next(p for p in resources["payloads"] if p["name"] == "login attempts")
    jar = ZitadelAttemptCookie(sealer, Clock(one["now"]), False)
    headers = Headers({"cookie": f"zitadel-attempt={one['sealed']}"})
    found = jar.read(Request("http://localhost/", "GET", headers))
    assert len(found) == 1 and len(found[0].resources or ()) == 2
    assert (found[0].projects or {})["https://payroll.example.com"] == "287456"


def test_AttemptWithoutAssuranceHasNone() -> None:
    wire = {"state": "s", "nonce": "n", "verifier": "v", "created_at": 1}
    assert ZitadelLoginAttempt.from_wire(wire).assurance is None


def test_LoginPageNeverNamesAnotherHostInNext() -> None:
    page = login_page_url("/login", "https://app.example.com//evil.example")
    assert page == "/login?next=%2Fevil.example"
