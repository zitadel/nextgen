from typing import Any

import fixture
import pytest

from zitadel_auth.authzen.authzen import (
    ZitadelAuthZenConfig,
    ZitadelAuthZenDecider,
    ZitadelEntity,
    ZitadelEvaluation,
)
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


@pytest.mark.parametrize(("role", "status"), [("admin", 200), ("owner", 403)])
def test_AnswersAUserWithTheRoleWithTheStatus(role: str, status: int) -> None:
    app = fixture.App()
    app.protect("/orders", app.auth.guards.role(ZitadelRole(role)))
    assert app.get("/orders")[0] == status


def test_AllowsNothing() -> None:
    app = fixture.faked()
    decider = ZitadelAuthZenDecider(app.auth, ZitadelAuthZenConfig(endpoint="http://127.0.0.1:1"))
    question = ZitadelEvaluation(
        ZitadelEntity("identity", "ada"), "read", ZitadelEntity("doc", "1")
    )
    with pytest.raises(ZitadelAuthError) as raised:
        decider.evaluate([question])
    assert raised.value.code == "server_unavailable"


def test_RefusesAnActionWithoutADecisionPoint() -> None:
    def check(auth: Any, principal: Any) -> None:
        assert not auth.can_answer(ZitadelAction("read"))
        with pytest.raises(ZitadelAuthError):
            auth.can(principal, ZitadelAction("read"))

    _ask(check)
