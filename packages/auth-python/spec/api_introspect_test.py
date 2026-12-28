from typing import Any

import fixture
import pytest

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.resource.verifier import ZitadelRemoteVerifier


def _asked(app: fixture.App) -> Any:
    return app.auth.resource(fixture.API, verifier=ZitadelRemoteVerifier(app.auth.token_client))


def test_AnAPIAsksTheServerAboutAToken() -> None:
    app = fixture.App()
    protected = _asked(app)
    protected.verify(app.auth.tokens.service(resource=fixture.API).token())
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        protected.verify(ZitadelAccessToken("not-a-token"))


def test_AnAPICannotAskAServerThatIsDown() -> None:
    faults = fixture.Faults()
    app = fixture.App(transport=faults)
    protected = _asked(app)
    token = app.auth.tokens.service(resource=fixture.API).token()
    faults.down = True
    with pytest.raises(ZitadelAuthError, match="server_unavailable"):
        protected.verify(token)
