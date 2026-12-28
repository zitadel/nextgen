import pytest

from zitadel_auth.credential import token
from zitadel_auth.failure.failure import ZitadelAuthError

_KINDS = (token.ZitadelAccessToken, token.ZitadelRefreshToken, token.ZitadelIdToken)


def test_SecretsNeverPrint() -> None:
    for kind in (*_KINDS, token.ZitadelSecret):
        value = kind("very-secret-value-0123456789abcdef")
        assert "very-secret" not in f"{value!r} {value} {[value]}"
        assert value.reveal() == "very-secret-value-0123456789abcdef"


def test_EmptyValuesAreRefused() -> None:
    for kind in (*_KINDS, token.ZitadelSecret):
        with pytest.raises(ZitadelAuthError):
            kind("")
