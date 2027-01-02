"""The settings of the web login and the hosted mode."""

from __future__ import annotations

import re
import unicodedata
from collections.abc import Mapping
from dataclasses import dataclass, replace

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.identifier.identifier import (
    ZitadelClientId,
    ZitadelIssuer,
    ZitadelProjectId,
    ZitadelScope,
)
from zitadel_auth.internal.text import is_secure_url

DEFAULT_LOGIN_PATH = "/login"
DEFAULT_PROXY_TIMEOUT = 5.0
_FLOW_PURPOSES = ("login", "register", "recovery", "profiling", "reauth", "link_account")
_BIDI = frozenset("\u061c\u200e\u200f\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069")


@dataclass(frozen=True)
class ZitadelLifetime:
    idle_seconds: int
    max_seconds: int


@dataclass(frozen=True)
class ZitadelSignInOptions:
    account_name: str = ""
    flow_purpose: str = ""
    team_id: str = ""


def _plain(value: str, limit: int) -> bool:
    # No control character and no character that changes the reading direction.
    return len(value) <= limit and not any(
        unicodedata.category(c) == "Cc" or c in _BIDI for c in value
    )


def check_sign_in_options(options: ZitadelSignInOptions) -> None:
    if options.flow_purpose and options.flow_purpose not in _FLOW_PURPOSES:
        raise config_invalid("flowPurpose")
    if not _plain(options.account_name, 254):
        raise config_invalid("accountName")
    if not _plain(options.team_id, 128):
        raise config_invalid("teamId")


def parse_local_path(value: str) -> str | None:
    """The value if it is a path on this application, else None."""
    if (
        not value.startswith("/")
        or value.startswith("//")
        or re.search(r"[\\\x00-\x1f\x7f\ud800-\udfff]", value)
    ):
        return None
    path = re.split(r"[?#]", value, maxsplit=1)[0]
    segments = path[1:].split("/")
    for index, segment in enumerate(segments):
        read = re.sub("%2e", ".", segment, flags=re.I)
        if read in (".", "..") or (read == "" and index != len(segments) - 1):
            return None
    return value


@dataclass(frozen=True, kw_only=True)
class ZitadelAuthConfig:
    """Durations are in seconds. ``check_config`` validates and fills the defaults."""

    issuer: str
    client_id: str | None = None
    client_secret: ZitadelSecret | None = None
    redirect_url: str | None = None
    secrets: tuple[ZitadelSecret, ...] | None = None
    lifetime: ZitadelLifetime | None = None
    scopes: tuple[ZitadelScope, ...] | None = None
    default_return_to: str | None = None
    leeway_seconds: float | None = None
    project_id: str | None = None
    project_secret: ZitadelSecret | None = None
    login_path: str | None = None
    sign_in: ZitadelSignInOptions | None = None
    trust_forwarded_headers: bool = False
    proxy_timeout: float | None = None

    @classmethod
    def from_env(cls, env: Mapping[str, str]) -> ZitadelAuthConfig:
        def required(name: str) -> str:
            value = env.get(name)
            if not value:
                raise config_invalid(name)
            return value

        def seconds(name: str) -> int:
            value = required(name)
            if not re.fullmatch(r"[1-9][0-9]*", value):
                raise config_invalid(name)
            return int(value)

        # Without a client ID, a project ID selects the hosted mode.
        if not env.get("ZITADEL_CLIENT_ID") and env.get("ZITADEL_PROJECT_ID"):
            return check_config(
                cls(
                    issuer=required("ZITADEL_URL"),
                    project_id=ZitadelProjectId.from_string(required("ZITADEL_PROJECT_ID")),
                    project_secret=ZitadelSecret(required("ZITADEL_PROJECT_SECRET")),
                )
            )
        issuer = required("ZITADEL_ISSUER")
        # An API needs no client ID. Set but empty is an error, so a lost value never makes
        # the client public.
        client_id = required("ZITADEL_CLIENT_ID") if "ZITADEL_CLIENT_ID" in env else None
        secret = None
        if "ZITADEL_CLIENT_SECRET" in env:
            if client_id is None:
                raise config_invalid("ZITADEL_CLIENT_ID")
            secret = ZitadelSecret(required("ZITADEL_CLIENT_SECRET"))
        config = cls(issuer=issuer, client_id=client_id, client_secret=secret)
        web = (
            "ZITADEL_REDIRECT_URL",
            "ZITADEL_SECRET",
            "ZITADEL_SESSION_IDLE",
            "ZITADEL_SESSION_MAX",
        )
        if any(name in env for name in web):
            redirect = required("ZITADEL_REDIRECT_URL")
            parts = [one.strip() for one in required("ZITADEL_SECRET").split(",")]
            # An empty entry is a lost secret, so it names the variable.
            if "" in parts:
                raise config_invalid("ZITADEL_SECRET")
            config = replace(
                config,
                redirect_url=redirect,
                secrets=tuple(ZitadelSecret(one) for one in parts),
                lifetime=ZitadelLifetime(
                    seconds("ZITADEL_SESSION_IDLE"), seconds("ZITADEL_SESSION_MAX")
                ),
            )
        return check_config(config)


def is_hosted(config: ZitadelAuthConfig) -> bool:
    return not config.client_id and bool(config.project_id)


def check_config(config: ZitadelAuthConfig) -> ZitadelAuthConfig:
    issuer = ZitadelIssuer.from_string(config.issuer or "")
    hosted = is_hosted(config)
    if hosted and config.project_secret is None:
        raise config_invalid("projectSecret")
    # Protecting an API needs no client ID. The flows that use one check it when they run.
    client_id = None
    if not hosted and config.client_id is not None:
        client_id = ZitadelClientId.from_string(config.client_id)
    login_path = config.login_path or DEFAULT_LOGIN_PATH
    if parse_local_path(login_path) is None:
        raise config_invalid("loginPath")
    check_sign_in_options(config.sign_in or ZitadelSignInOptions())
    proxy_timeout = DEFAULT_PROXY_TIMEOUT if config.proxy_timeout is None else config.proxy_timeout
    if not proxy_timeout > 0:
        raise config_invalid("proxyTimeout")
    redirect, secrets, lifetime = config.redirect_url, config.secrets, config.lifetime
    if redirect is not None and (not is_secure_url(redirect) or "#" in redirect):
        raise config_invalid("redirectUrl")
    # The hosted mode keeps no session of its own, so it needs no secret.
    if not hosted and (redirect is not None or secrets is not None or lifetime is not None):
        if client_id is None:
            raise config_invalid("clientId")
        if redirect is None:
            raise config_invalid("redirectUrl")
        if not secrets or any(len(one.reveal().encode()) < 32 for one in secrets):
            raise config_invalid("secrets")
        if lifetime is None:
            raise config_invalid("lifetime")
        if not lifetime.idle_seconds > 0:
            raise config_invalid("lifetime.idle")
        if not lifetime.max_seconds > 0 or lifetime.max_seconds < lifetime.idle_seconds:
            raise config_invalid("lifetime.max")
    back = config.default_return_to
    if back is not None and not re.match(r"/(?![/\\])", back):
        raise config_invalid("defaultReturnTo")
    if config.leeway_seconds is not None and not 0 <= config.leeway_seconds <= 300:
        raise config_invalid("leewaySeconds")
    return replace(
        config,
        issuer=issuer,
        client_id=client_id,
        login_path=login_path,
        proxy_timeout=proxy_timeout,
        default_return_to="/" if back is None else back,
        leeway_seconds=60 if config.leeway_seconds is None else config.leeway_seconds,
    )
