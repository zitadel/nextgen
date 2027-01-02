import pytest

from zitadel_auth.credential import token
from zitadel_auth.failure.failure import ZitadelAuthError

_KINDS = (token.ZitadelAccessToken, token.ZitadelRefreshToken, token.ZitadelIdToken)


def test_HidesTheValueOfASecretOnEveryPath() -> None:
    for kind in (*_KINDS, token.ZitadelSecret):
        value = kind("very-secret-value-0123456789abcdef")
        assert "very-secret" not in f"{value!r} {value} {[value]}"
        assert value.reveal() == "very-secret-value-0123456789abcdef"


def test_RefusesAnEmptyValue() -> None:
    with pytest.raises(ZitadelAuthError) as raised:
        token.ZitadelSecret("")
    assert raised.value.setting == "secret"


def test_RefusesEmptyTokens() -> None:
    for kind in _KINDS:
        with pytest.raises(ZitadelAuthError):
            kind("")
