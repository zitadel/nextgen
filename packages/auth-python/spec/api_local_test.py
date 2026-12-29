from collections.abc import Callable

import fixture
import pytest

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import wrap
from zitadel_auth.port.transport import Response


def _local(change: Callable[[str], str], **claims: object) -> int:
    """Calls a protected API with a token of the fake server, changed by ``change``."""
    app = fixture.faked()
    guard = app.auth.resource(fixture.API).guard()
    app.pages["/api"] = wrap(guard, lambda request, context: Response(200))
    token = change(app.fake.token({"aud": fixture.API, **claims}))
    return app.send("/api", headers={"authorization": f"Bearer {token}"})[0]


def test_AcceptsATokenForThisAPIAndRefusesOneForAnother() -> None:
    app = fixture.App()
    token = app.auth.tokens.service(resource=fixture.API).token()
    app.auth.resource(fixture.API, callers=("user", "service")).verify(token)
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        app.auth.resource("https://billing.example.com").verify(token)


def test_RefusesAChangedToken() -> None:
    app = fixture.App()
    token = app.auth.tokens.service(resource=fixture.API).token()
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        app.auth.resource(fixture.API).verify(ZitadelAccessToken(token.reveal() + "x"))


def test_AcceptsAnUnchangedToken() -> None:
    assert _local(lambda token: token) == 200


def test_RefusesAnExpiredToken() -> None:
    assert _local(lambda token: token, exp=1_000_000) == 401


def test_RefusesATokenInTheAddress() -> None:
    app = fixture.faked()
    guard = app.auth.resource(fixture.API).guard()
    app.pages["/api"] = wrap(guard, lambda request, context: Response(200))
    token = app.fake.token({"aud": fixture.API})
    assert app.send(f"/api?access_token={token}")[0] >= 400
