from collections.abc import Callable
from dataclasses import FrozenInstanceError, replace
from typing import Any

import pytest

import zitadel_auth.config as config_package
from zitadel_auth.config.config import (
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


def _sign_in(values: dict) -> ZitadelSignInOptions:
    return ZitadelSignInOptions(
        account_name=values.get("accountName", ""),
        flow_purpose=values.get("flowPurpose", ""),
        team_id=values.get("teamId", ""),
    )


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


_MISSING = [
    (_WEB, name)
    for name in (
        "ZITADEL_ISSUER",
        "ZITADEL_REDIRECT_URL",
        "ZITADEL_SECRET",
        "ZITADEL_SESSION_IDLE",
        "ZITADEL_SESSION_MAX",
    )
] + [(_HOSTED_ENV, name) for name in ("ZITADEL_URL", "ZITADEL_PROJECT_SECRET")]


def test_keeps_the_internal_parts_out_of_the_public_module() -> None:
    for name in ("check_config", "check_sign_in_options"):
        assert not hasattr(config_package, name)


def test_reads_every_variable() -> None:
    config = ZitadelAuthConfig.from_env(_WEB)
    assert config.lifetime == ZitadelLifetime(60, 120)
    assert len(config.secrets or ()) == 2
    assert config.client_secret is None
    with pytest.raises(FrozenInstanceError):
        config.issuer = "https://other.example.com"  # type: ignore[misc]


def test_needs_no_client_id_to_check_tokens() -> None:
    config = ZitadelAuthConfig.from_env({"ZITADEL_ISSUER": "https://id.example.com"})
    assert config.client_id is None


def test_needs_only_two_variables_without_web_login() -> None:
    config = ZitadelAuthConfig.from_env(
        {"ZITADEL_ISSUER": "https://id.example.com", "ZITADEL_CLIENT_ID": "app"}
    )
    assert config.redirect_url is None


@pytest.mark.parametrize(("base", "name"), _MISSING)
def test_names_the_missing_variable(base: dict[str, str], name: str) -> None:
    env = {key: value for key, value in base.items() if key != name}
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelAuthConfig.from_env(env)
    assert raised.value.setting == name


def test_refuses_a_secret_that_is_set_but_empty() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelAuthConfig.from_env({**_WEB, "ZITADEL_CLIENT_SECRET": ""})
    assert raised.value.setting == "ZITADEL_CLIENT_SECRET"


@pytest.mark.parametrize(
    ("name", "value"),
    [
        ("ZITADEL_ISSUER", ""),
        ("ZITADEL_CLIENT_ID", ""),
        ("ZITADEL_SESSION_IDLE", "x"),
        ("ZITADEL_SESSION_MAX", "0"),
        ("ZITADEL_SECRET", "a,,b"),
    ],
)
def test_names_the_wrong_variable_set_to(name: str, value: str) -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        ZitadelAuthConfig.from_env({**_WEB, name: value})
    assert raised.value.setting == name


def test_fills_the_leeway_and_the_return_address() -> None:
    config = check_config(_bare())
    assert config.leeway_seconds == 60
    assert config.default_return_to == "/"
    assert config.redirect_url is None


def test_keeps_a_leeway_of_0() -> None:
    assert check_config(_bare(leeway_seconds=0)).leeway_seconds == 0


def test_keeps_a_leeway_of_5_minutes() -> None:
    assert check_config(_bare(leeway_seconds=300)).leeway_seconds == 300


def test_refuses_web_settings_without_a_client_id() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        check_config(replace(ZitadelAuthConfig.from_env(_WEB), client_id=None))
    assert raised.value.setting == "clientId"


def _bare(**changes: object) -> ZitadelAuthConfig:
    return replace(ZitadelAuthConfig(issuer="https://a.example", client_id="app"), **changes)


def _hosted(**changes: object) -> ZitadelAuthConfig:
    return replace(ZitadelAuthConfig.from_env(_HOSTED_ENV), **changes)


@pytest.mark.parametrize(
    ("build", "setting"),
    [
        (lambda: _bare(issuer="http://id.example.com"), "issuer"),
        (lambda: _bare(client_id=""), "clientId"),
        (lambda: _bare(default_return_to="//evil.example"), "defaultReturnTo"),
        (lambda: _bare(leeway_seconds=-1), "leewaySeconds"),
        (lambda: _bare(leeway_seconds=301), "leewaySeconds"),
        (lambda: _bare(leeway_seconds=float("inf")), "leewaySeconds"),
        (lambda: _valid(redirect_url="http://app.example.com/cb"), "redirectUrl"),
        (lambda: _valid(redirect_url="https://app.example.com/cb#part"), "redirectUrl"),
        (lambda: _valid(redirect_url="https://app.example.com/cb#"), "redirectUrl"),
        (lambda: _valid(secrets=(ZitadelSecret("short"),)), "secrets"),
        (lambda: _valid(lifetime=ZitadelLifetime(10, 5)), "lifetime.max"),
        (lambda: _hosted(project_secret=None), "projectSecret"),
        (lambda: _hosted(proxy_timeout=-1), "proxyTimeout"),
        (lambda: _hosted(sign_in=ZitadelSignInOptions(flow_purpose="other")), "flowPurpose"),
    ],
)
def test_refuses_a_wrong_setting(build: Callable[[], ZitadelAuthConfig], setting: str) -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        check_config(build())
    assert raised.value.setting == setting


@pytest.mark.parametrize(
    ("setting", "changes"),
    [
        ("redirectUrl", {"redirect_url": None}),
        ("secrets", {"secrets": None}),
        ("lifetime", {"lifetime": None}),
    ],
)
def test_refuses_a_missing_setting(setting: str, changes: dict[str, object]) -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        check_config(_valid(**changes))
    assert raised.value.setting == setting


def test_accepts_complete_web_settings() -> None:
    check_config(_valid())


def test_refuses_an_idle_time_of_0() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        check_config(_valid(lifetime=ZitadelLifetime(0, 5)))
    assert raised.value.setting == "lifetime.idle"


def test_reads_the_three_variables() -> None:
    config = ZitadelAuthConfig.from_env(_HOSTED_ENV)
    assert is_hosted(config)
    assert (config.issuer, config.project_id) == ("https://id.example.com", "p")
    assert config.project_secret is not None and config.project_secret.reveal() == "s"


def test_stays_in_the_oidc_mode_with_a_project_id() -> None:
    config = ZitadelAuthConfig.from_env({**_WEB, "ZITADEL_PROJECT_ID": "p"})
    assert not is_hosted(config)
    assert (config.issuer, config.client_id) == ("https://id.example.com", "app")


def test_fills_the_login_page_and_the_time_limit() -> None:
    config = check_config(ZitadelAuthConfig.from_env(_HOSTED_ENV))
    assert (config.login_path, config.proxy_timeout) == ("/login", 5.0)
    assert config.trust_forwarded_headers is False


def test_needs_no_web_secret_with_a_redirect_address() -> None:
    redirect = "https://app.example.com/auth/callback"
    config = replace(ZitadelAuthConfig.from_env(_HOSTED_ENV), redirect_url=redirect)
    assert check_config(config).redirect_url == redirect


@pytest.mark.parametrize(
    ("kind", "value"),
    [("login", path) for path in _HOSTED["loginPaths"]["valid"]]
    + [("sign_in", values) for values in _HOSTED["signInOptions"]["valid"]],
)
def test_accepts(kind: str, value: Any) -> None:
    if kind == "login":
        assert check_config(_bare(login_path=value)).login_path == value
    else:
        check_sign_in_options(_sign_in(value))


@pytest.mark.parametrize(
    ("kind", "value"),
    [("login", path) for path in _HOSTED["loginPaths"]["invalid"]]
    + [("sign_in", values) for values in _HOSTED["signInOptions"]["invalid"]],
)
def test_refuses(kind: str, value: Any) -> None:
    if kind == "login":
        if value != "":
            with pytest.raises(ZitadelAuthError) as raised:
                check_config(_bare(login_path=value))
            assert raised.value.setting == "loginPath"
        assert parse_local_path(value) is None
    else:
        with pytest.raises(ZitadelAuthError):
            check_sign_in_options(_sign_in(value))
