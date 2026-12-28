import pytest
import vectors

from zitadel_auth.config.config import (
    DEFAULT_LOGIN_PATH,
    ZitadelAuthConfig,
    ZitadelLifetime,
    ZitadelSignInOptions,
    check_config,
    is_hosted,
    check_sign_in_options,
    parse_local_path,
)
from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError

_HOSTED = vectors.load("hosted")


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
    ):
        with pytest.raises(ZitadelAuthError):
            check_config(_valid(**changes))

