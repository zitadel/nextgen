from typing import Any

import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.guard.guard import wrap
from zitadel_auth.identifier.identifier import ZitadelRole
from zitadel_auth.permission.permission import ZitadelAction
from zitadel_auth.port.transport import Request, Response


def _ask(check: Any) -> None:
    app = fixture.App()

    def page(request: Request, context: Any) -> Response:
        check(app.auth, context.principal)
        return Response(200)

    app.pages["/can"] = wrap(app.auth.guards.login(), page)
    assert app.get("/can")[0] == 200


def test_TheRolesOfATokenAnswerQuestions() -> None:
    def check(auth: Any, principal: Any) -> None:
        assert auth.can(principal, ZitadelRole("admin"))
        assert not auth.can(principal, ZitadelRole("owner"))

    _ask(check)


def test_AnActionWithoutADecisionPointIsRefused() -> None:
    def check(auth: Any, principal: Any) -> None:
        with pytest.raises(ZitadelAuthError):
            auth.can(principal, ZitadelAction("read"))

    _ask(check)
