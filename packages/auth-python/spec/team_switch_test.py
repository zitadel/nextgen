from typing import Any

import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import wrap
from zitadel_auth.port.transport import Request, Response


def _switch(team: str, app: fixture.App, check: Any) -> None:
    def page(request: Request, context: Any) -> Response:
        check(lambda: app.auth.sessions.switch_team(context.session, team))
        return Response(200)

    app.pages["/switch"] = wrap(app.auth.guards.login(), page)
    assert app.get("/switch")[0] == 200


def test_NeedsANewLoginForAnotherTeam() -> None:
    def check(switch: Any) -> None:
        with pytest.raises(ZitadelAuthError, match="login_required"):
            switch()

    _switch("other", fixture.App(), check)


def test_TheTeamOfTheSessionNeedsNoNewLogin() -> None:
    _switch("acme", fixture.App(), lambda switch: switch())
