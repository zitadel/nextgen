from typing import Any

import fixture
import pytest

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import wrap
from zitadel_auth.port.transport import Response
from zitadel_auth.resource.verifier import ZitadelRemoteVerifier


def _asked(app: fixture.App) -> Any:
    return app.auth.resource(fixture.API, verifier=ZitadelRemoteVerifier(app.auth.token_client))


def _guarded(app: fixture.App, audience: str = fixture.API) -> str:
    """Protects the API at the audience and returns a token that the fake server calls active."""
    verifier = ZitadelRemoteVerifier(app.auth.token_client)
    guard = app.auth.resource(audience, verifier=verifier).guard()
    app.pages["/api"] = wrap(guard, lambda request, context: Response(200))
    return app.fake.token({"aud": fixture.API})


def test_RefusesATokenTheServerDoesNotKnow() -> None:
    app = fixture.App()
    protected = _asked(app)
    protected.verify(app.auth.tokens.service(resource=fixture.API).token())
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        protected.verify(ZitadelAccessToken("not-a-token"))


def test_AcceptsATokenThatTheServerCallsActive() -> None:
    app = fixture.faked()
    token = _guarded(app)
    assert app.send("/api", headers={"authorization": f"Bearer {token}"})[0] == 200


def test_RefusesAnActiveTokenForAnotherAPI() -> None:
    app = fixture.faked()
    token = _guarded(app, "https://other.example.com")
    assert app.send("/api", headers={"authorization": f"Bearer {token}"})[0] == 401


def test_Answers503WhenTheServerCannotBeAsked() -> None:
    app = fixture.faked()
    app.fake.answers["/introspect"] = lambda: Response(503)
    token = _guarded(app)
    assert app.send("/api", headers={"authorization": f"Bearer {token}"})[0] == 503


def test_AnAPICannotAskAServerThatIsDown() -> None:
    faults = fixture.Faults()
    app = fixture.App(transport=faults)
    protected = _asked(app)
    token = app.auth.tokens.service(resource=fixture.API).token()
    faults.down = True
    with pytest.raises(ZitadelAuthError, match="server_unavailable"):
        protected.verify(token)
