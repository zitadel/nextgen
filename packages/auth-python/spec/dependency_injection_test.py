from typing import Any

import fixture

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import ZitadelGuardResult, refuse
from zitadel_auth.port.port import ZitadelMemoryCache, urllib_transport
from zitadel_auth.port.transport import Request
from zitadel_auth.token.token import ZitadelTokens


class _Cache(ZitadelMemoryCache):
    reads = 0

    def get(self, key: str) -> Any:
        _Cache.reads += 1
        return super().get(key)


class _Seeing(ZitadelMemoryCache):
    def __init__(self, seen: list[str]) -> None:
        super().__init__()
        self.seen = seen

    def put(self, key: str, value: Any, life: float) -> None:
        self.seen.append("cache")
        super().put(key, value, life)


class _Remembering:
    def __init__(self, seen: list[str]) -> None:
        self.seen = seen

    def after_login(self, session: Any) -> Any:
        self.seen.append(session.user_id)
        return session


class _Refusing:
    def after_login(self, session: Any) -> Any:
        raise ZitadelAuthError("login_refused")


def test_UsesTheCacheAndTheLoginHookOfTheApplication() -> None:
    seen: list[str] = []
    app = fixture.App(cache=_Seeing(seen), login_hooks=[_Remembering(seen)])
    app.protect()
    app.get("/orders")
    assert "ada" in seen and "cache" in seen


def test_EndsALoginThatTheHookRefuses() -> None:
    app = fixture.App(login_hooks=[_Refusing()])
    app.protect()
    assert app.get("/orders")[0] == 403
    assert not any("session" in cookie.name for cookie in app.jar)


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
