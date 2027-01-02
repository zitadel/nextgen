"""The names and guides that all Zitadel auth libraries share."""

from __future__ import annotations

import re
from dataclasses import fields
from pathlib import Path

import pytest
from helpers import APP, world

from zitadel_auth.config.config import ZitadelAuthConfig, ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelErrorCode
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.transport import Headers, Request
from zitadel_auth.session.sources import ZitadelMemoryStore, ZitadelStoredSession
from zitadel_auth.testkit.fakes import TEST_SECRET

PACKAGE = Path(__file__).resolve().parents[1]
SOURCE = "\n".join(
    path.read_text(encoding="utf8") for path in sorted((PACKAGE / "src").rglob("*.py"))
)

ERROR_CODES = [
    "assurance_required",
    "callback_invalid",
    "config_invalid",
    "credential_failed",
    "issuer_mismatch",
    "issuer_not_allowed",
    "login_refused",
    "login_required",
    "permission_missing",
    "proof_invalid",
    "proof_limit_reached",
    "proof_repeated",
    "renewal_refused",
    "server_refused",
    "server_unavailable",
    "session_too_large",
    "store_unavailable",
    "token_expired",
    "token_invalid",
    "try_again",
    "webhook_invalid",
]

ENVIRONMENT = [
    "ZITADEL_ISSUER",
    "ZITADEL_CLIENT_ID",
    "ZITADEL_CLIENT_SECRET",
    "ZITADEL_REDIRECT_URL",
    "ZITADEL_SECRET",
    "ZITADEL_SESSION_IDLE",
    "ZITADEL_SESSION_MAX",
    "ZITADEL_URL",
    "ZITADEL_PROJECT_ID",
    "ZITADEL_PROJECT_SECRET",
]

SETTINGS = [
    "issuer",
    "client_id",
    "client_secret",
    "redirect_url",
    "secrets",
    "lifetime",
    "scopes",
    "default_return_to",
    "leeway",
    "timeout",
    "mfa_acr_values",
    "project_id",
    "project_secret",
    "login_path",
    "sign_in",
    "trust_forwarded_headers",
    "proxy_timeout",
]

# A duration names its unit in some libraries.
SETTING_UNITS = {"leeway": "leeway_seconds", "timeout": "timeout", "proxy_timeout": "proxy_timeout"}

COOKIES = {"session": "session", "attempt": "attempt", "logoutState": "logout"}

CACHE_KEYS = [
    "zitadel:keys:",
    "zitadel:metadata:",
    "zitadel:token:",
    "zitadel:renewal:",
    "zitadel:introspection:",
    "zitadel:attempt:",
    "zitadel:replay:",
    "zitadel:mcp:",
    "zitadel:mcp:question:",
]

README_SECTIONS = [
    "Install",
    "Supported frameworks",
    "Quick start",
    "Login",
    "Protect routes",
    "Protect an API",
    "Protect an MCP server",
    "Sessions and logout",
    "Hosted login",
    "Permissions",
    "Configuration",
    "Testing",
    "Examples",
    "License",
]

SKILL_SECTIONS = [
    "Rules",
    "Getting started",
    "Login",
    "Protect routes",
    "Protect an API",
    "Protect an MCP server",
    "Sessions and logout",
    "Hosted login",
    "Permissions",
    "Errors",
    "Testing",
]


def headings(name: str) -> list[str]:
    text = (PACKAGE / name).read_text(encoding="utf8")
    text = re.sub(r"```.*?```", "", text, flags=re.DOTALL)
    return re.findall(r"^## (.+)$", text, flags=re.MULTILINE)


def test_has_the_same_error_codes() -> None:
    assert sorted(code.value for code in ZitadelErrorCode) == sorted(ERROR_CODES)


def test_reads_the_same_variables() -> None:
    for name in ENVIRONMENT:
        assert f'"{name}"' in SOURCE


def test_has_the_same_settings() -> None:
    settings = {field.name for field in fields(ZitadelAuthConfig)} | {
        field.name for field in fields(ZitadelAuthOptions)
    }
    for name in SETTINGS:
        assert SETTING_UNITS.get(name, name) in settings


@pytest.mark.parametrize(
    ("path", "method", "status"),
    [
        pytest.param("/auth/login", "GET", 302, id="serves the route login"),
        pytest.param("/auth/callback", "GET", 400, id="serves the route callback"),
        pytest.param("/auth/logout", "POST", 303, id="serves the route logout"),
        pytest.param("/auth/logout/callback", "GET", 400, id="serves the route logoutReturn"),
    ],
)
def test_serves_the_route(path: str, method: str, status: int) -> None:
    _, auth = world()
    response = auth.routes()(Request(f"{APP}{path}", method, Headers()))
    assert response.status == status


def test_serves_the_route_backChannelLogout_with_an_indexed_store() -> None:
    sessions = ZitadelStoredSession(
        sealer=ZitadelSealer([ZitadelSecret(TEST_SECRET)]),
        lifetime=ZitadelLifetime(600, 3600),
        store=ZitadelMemoryStore(),
    )
    _, auth = world(session_source=sessions)
    response = auth.routes()(Request(f"{APP}/auth/backchannel-logout", "POST", Headers()))
    assert response.status == 400


def test_serves_the_hosted_proxy_under_the_same_path() -> None:
    assert '"/__nextgen"' in SOURCE


def test_splits_the_session_cookie_in_the_same_way() -> None:
    assert "4000" in SOURCE


def test_names_the_cookies_the_same() -> None:
    for name in COOKIES.values():
        assert f'"{name}"' in SOURCE


def test_uses_the_same_cache_keys() -> None:
    for prefix in CACHE_KEYS:
        assert prefix in SOURCE


def test_readme_md_has_the_sections_of_all_libraries() -> None:
    assert headings("README.md") == README_SECTIONS


def test_skill_md_has_the_sections_of_all_libraries() -> None:
    assert headings("SKILL.md") == SKILL_SECTIONS


def test_skill_md_has_no_deeper_headings_as_in_the_other_libraries() -> None:
    assert not re.search(r"^###", (PACKAGE / "SKILL.md").read_text(encoding="utf8"), re.M)


def test_readme_md_names_each_setting_that_the_library_reads() -> None:
    readme = (PACKAGE / "README.md").read_text(encoding="utf8")
    read = re.findall(r"ZITADEL_[A-Z_]+", SOURCE)
    options = [field.name for field in fields(ZitadelAuthOptions)]
    missing = [name for name in [*read, *options] if f"`{name}`" not in readme]
    assert missing == []
