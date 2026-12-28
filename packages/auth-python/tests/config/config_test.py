import pytest
import vectors

from zitadel_auth.config.config import (
    ZitadelSignInOptions,
    check_sign_in_options,
    parse_local_path,
)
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
