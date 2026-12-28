import pytest

from zitadel_auth.config.config import (
    DEFAULT_LOGIN_PATH,
    ZitadelAuthConfig,
    ZitadelLifetime,
    ZitadelSignInOptions,
    check_config,
    check_sign_in_options,
    is_hosted,
    parse_local_path,
)
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError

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


def test_LoginPathVectors() -> None:
    for path in _HOSTED["loginPaths"]["valid"]:
        assert parse_local_path(path) is not None, path
    for path in _HOSTED["loginPaths"]["invalid"]:
        assert parse_local_path(path) is None, path


def test_SignInOptionVectors() -> None:
    def options(values: dict) -> ZitadelSignInOptions:
        return ZitadelSignInOptions(
            account_name=values.get("accountName", ""),
            flow_purpose=values.get("flowPurpose", ""),
            team_id=values.get("teamId", ""),
        )

    for values in _HOSTED["signInOptions"]["valid"]:
        check_sign_in_options(options(values))
    for values in _HOSTED["signInOptions"]["invalid"]:
        with pytest.raises(ZitadelAuthError):
            check_sign_in_options(options(values))


_WEB = {
    "ZITADEL_ISSUER": "https://id.example.com",
    "ZITADEL_CLIENT_ID": "app",
    "ZITADEL_REDIRECT_URL": "https://app.example.com/auth/callback",
    "ZITADEL_SECRET": "a" * 32 + "," + "b" * 32,
    "ZITADEL_SESSION_IDLE": "60",
    "ZITADEL_SESSION_MAX": "120",
}
_HOSTED_ENV = {
    "ZITADEL_URL": "https://id.example.com",
    "ZITADEL_PROJECT_ID": "p",
    "ZITADEL_PROJECT_SECRET": "s",
}


def _valid(**changes: object) -> ZitadelAuthConfig:
    values: dict = {
        "issuer": "https://id.example.com",
        "client_id": "app",
        "redirect_url": "https://app.example.com/cb",
        "secrets": (ZitadelSecret("a" * 32),),
        "lifetime": ZitadelLifetime(60, 120),
        **changes,
    }
    return ZitadelAuthConfig(**values)


def test_FromEnv() -> None:
    config = ZitadelAuthConfig.from_env(_WEB)
    assert config.client_id == "app" and len(config.secrets or ()) == 2
    assert config.lifetime == ZitadelLifetime(60, 120)


def test_FromEnvNamesTheVariable() -> None:
    for name in _WEB:
        env = {**_WEB, name: ""}
        with pytest.raises(ZitadelAuthError) as raised:
            ZitadelAuthConfig.from_env(env)
        assert raised.value.setting == name
    with pytest.raises(ZitadelAuthError):
        ZitadelAuthConfig.from_env({**_WEB, "ZITADEL_CLIENT_SECRET": ""})


def test_HostedSettingsFromEnv() -> None:
    config = ZitadelAuthConfig.from_env(_HOSTED_ENV)
    assert is_hosted(config) and config.project_id == "p"


def test_HostedDefaults() -> None:
    config = ZitadelAuthConfig.from_env(_HOSTED_ENV)
    assert config.login_path == DEFAULT_LOGIN_PATH and config.proxy_timeout


def test_AClientIDKeepsTheOIDCSettings() -> None:
    config = ZitadelAuthConfig.from_env({**_WEB, "ZITADEL_PROJECT_ID": "p"})
    assert not is_hosted(config) and config.client_id == "app"


def test_WithDefaults() -> None:
    config = check_config(_valid())
    assert config.default_return_to == "/" and config.leeway_seconds == 60


def test_ValidateWebLogin() -> None:
    for changes in (
        {"redirect_url": None},
        {"redirect_url": "http://app.example.com/cb"},
        {"secrets": None},
        {"secrets": (ZitadelSecret("short"),)},
        {"lifetime": None},
        {"lifetime": ZitadelLifetime(120, 60)},
        {"default_return_to": "//evil.example"},
        {"leeway_seconds": -1},
        {"leeway_seconds": 301},
        {"leeway_seconds": float("inf")},
        {"client_id": None},
    ):
        with pytest.raises(ZitadelAuthError):
            check_config(_valid(**changes))
    assert check_config(_valid(leeway_seconds=300)).leeway_seconds == 300


def test_AnApiNeedsNoClientID() -> None:
    api = _valid(client_id=None, redirect_url=None, secrets=None, lifetime=None)
    assert check_config(api).client_id is None
    assert (
        ZitadelAuthConfig.from_env({"ZITADEL_ISSUER": "https://id.example.com"}).client_id is None
    )
