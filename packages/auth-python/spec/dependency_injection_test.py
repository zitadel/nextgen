from typing import Any

import fixture

from zitadel_auth.guard.guard import ZitadelGuardResult, refuse
from zitadel_auth.port.port import ZitadelMemoryCache, urllib_transport
from zitadel_auth.port.transport import Request
from zitadel_auth.token.token import ZitadelTokens


class _Cache(ZitadelMemoryCache):
    reads = 0

    def get(self, key: str) -> Any:
        _Cache.reads += 1
        return super().get(key)


def test_TheCacheOfTheApplicationIsUsed() -> None:
    fixture.App(cache=_Cache()).auth.ready()
    assert _Cache.reads


class _Closed:
    def decide(self, request: Request, context: Any = None) -> ZitadelGuardResult:
        return refuse(418, "permission_missing")


def test_AGuardOfTheApplicationWorksLikeABuiltInOne() -> None:
    app = fixture.App()
    app.protect("/closed", _Closed())
    assert app.get("/closed")[0] == 418


def test_AServiceTokenSourceIsBuiltFromItsParts() -> None:
    auth = fixture.App(transport=urllib_transport).auth
    tokens = ZitadelTokens(
        client=auth.token_client, services=auth.services, client_id="test-client"
    )
    assert tokens.service().token().reveal()
