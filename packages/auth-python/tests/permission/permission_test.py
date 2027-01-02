from typing import Any

import pytest
from helpers import code_of

from zitadel_auth.dialect.dialect import ZitadelPrincipal
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.permission.permission import (
    ZitadelAction,
    ZitadelAnswer,
    ZitadelObjectRef,
    ZitadelPermissions,
    ZitadelQuestion,
    ZitadelRoleDecider,
    ZitadelScopeDecider,
)

_ADA = ZitadelPrincipal(
    kind="user", id="ada", team="t", roles={"admin": ["t"]}, scopes=(ZitadelScope("read"),)
)


def test_KeepsRolesAndScopesApart() -> None:
    permissions = ZitadelPermissions()
    questions = [
        ZitadelQuestion(_ADA, ZitadelRole("admin")),
        ZitadelQuestion(_ADA, ZitadelScope("write")),
        ZitadelQuestion(_ADA, ZitadelScope("read")),
    ]
    assert [a.allowed for a in permissions.decide(questions)] == [True, False, True]
    assert not permissions.decide([ZitadelQuestion(_ADA, ZitadelScope("admin"))])[0].allowed
    assert not permissions.decide([ZitadelQuestion(_ADA, ZitadelRole("root"))])[0].allowed
    action = ZitadelQuestion(_ADA, ZitadelAction("x"), ZitadelObjectRef("a", "1"))
    assert code_of(lambda: permissions.decide([action])) == "config_invalid"

    class Odd:
        def decide(self, asked):  # type: ignore[no-untyped-def]
            return [ZitadelAnswer("yes") for _ in asked]  # type: ignore[arg-type]

    assert not ZitadelPermissions([Odd()]).decide([action])[0].allowed


def test_LooksAtTheNamedTeam() -> None:
    question = ZitadelQuestion(_ADA, ZitadelRole("admin"), team="other")
    assert not ZitadelPermissions().decide([question])[0].allowed


def test_NeverCountsARoleOfSomeTeamWhenTheCallerHasNoTeam() -> None:
    nobody = ZitadelPrincipal(kind="user", id="bo", roles={"admin": ["t"]})
    answer = ZitadelPermissions().decide([ZitadelQuestion(nobody, ZitadelRole("admin"))])
    assert not answer[0].allowed
    named = ZitadelQuestion(nobody, ZitadelRole("admin"), team="t")
    assert ZitadelPermissions().decide([named])[0].allowed


def test_RefusesARoleThatBelongsToNoTeam() -> None:
    nobody = ZitadelPrincipal(kind="user", id="bo", roles={"admin": []})
    answer = ZitadelRoleDecider().decide([ZitadelQuestion(nobody, ZitadelRole("admin"))])
    assert not answer[0].allowed
    assert (
        not ZitadelPermissions().decide([ZitadelQuestion(nobody, ZitadelRole("admin"))])[0].allowed
    )


class _Allowing:
    def decide(self, questions: Any) -> list[ZitadelAnswer]:
        return [ZitadelAnswer(True) for _ in questions]


class _Silent:
    def decide(self, questions: Any) -> list[ZitadelAnswer]:
        return []


def test_GivesAnActionToTheOwnDecider() -> None:
    question = ZitadelQuestion(_ADA, ZitadelAction("edit"), ZitadelObjectRef("document", "42"))
    assert ZitadelPermissions([_Allowing()]).decide([question]) == [ZitadelAnswer(True)]


def test_GivesConfigInvalidForAQuestionThatNothingCanAnswer() -> None:
    assert (
        code_of(lambda: ZitadelPermissions().decide([ZitadelQuestion(_ADA, ZitadelAction("read"))]))
        == "config_invalid"
    )
    question = ZitadelQuestion(_ADA, ZitadelRole("a"), ZitadelObjectRef("document", "1"))
    assert code_of(lambda: ZitadelPermissions().decide([question])) == "config_invalid"


def test_DeniesWhenADeciderAnswersNothing() -> None:
    question = ZitadelQuestion(_ADA, ZitadelAction("read"))
    assert code_of(lambda: ZitadelPermissions([_Silent()]).decide([question])) == "server_refused"


def test_RefusesARoleQuestionToTheScopeDecider() -> None:
    question = ZitadelQuestion(_ADA, ZitadelRole("admin"))
    assert code_of(lambda: ZitadelScopeDecider().decide([question])) == "config_invalid"


def test_RefusesEmptyNames() -> None:
    with pytest.raises(ZitadelAuthError) as action:
        ZitadelAction.from_string("")
    assert action.value.setting == "action"
    with pytest.raises(ZitadelAuthError) as object_ref:
        ZitadelObjectRef("", "1")
    assert object_ref.value.setting == "object"
