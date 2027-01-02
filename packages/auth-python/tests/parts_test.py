from __future__ import annotations

from typing import Any

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.dialect.dialect import ZitadelV4Dialect, ZitadelV5Dialect
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.parts import create_parts

_CONFIG = ZitadelAuthConfig(issuer="https://id.example.com", client_id="app")


def test_FillsEveryPartWithADefault() -> None:
    parts = create_parts(_CONFIG, ZitadelAuthOptions())
    assert parts.services.locker is not None and parts.services.cache is not None
    assert parts.credential is not None and parts.dialect is not None
    auth = ZitadelAuth(_CONFIG)
    assert auth.cache is not None and auth.clock.now() > 0


def test_ReadsTheNextgenDialectUnlessAnOptionNamesAnother() -> None:
    assert isinstance(create_parts(_CONFIG, ZitadelAuthOptions()).dialect, ZitadelV5Dialect)
    v4 = ZitadelV4Dialect()
    assert create_parts(_CONFIG, ZitadelAuthOptions(dialect=v4)).dialect is v4


class _Credential:
    def authenticate(self, request: Any) -> Any:
        return request


def test_UsesThePartThatAnOptionNames() -> None:
    credential = _Credential()
    auth = ZitadelAuth(_CONFIG, ZitadelAuthOptions(credential=credential))
    assert auth.credential is credential
