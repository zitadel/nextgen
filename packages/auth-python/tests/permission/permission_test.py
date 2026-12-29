from typing import Any

from helpers import code_of

from zitadel_auth.dialect.dialect import ZitadelPrincipal
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.permission.permission import (
    ZitadelAction,
    ZitadelAnswer,
    ZitadelObjectRef,
    ZitadelPermissions,
    ZitadelQuestion,
    ZitadelScopeDecider,
)

_ADA = ZitadelPrincipal(
    kind="user", id="ada", team="t", roles={"admin": ["t"]}, scopes=(ZitadelScope("read"),)
)


def test_Decide() -> None:
    permissions = ZitadelPermissions()
    questions = [
        ZitadelQuestion(_ADA, ZitadelRole("admin")),
        ZitadelQuestion(_ADA, ZitadelScope("write")),
        ZitadelQuestion(_ADA, ZitadelScope("read")),
    ]
    assert [a.allowed for a in permissions.decide(questions)] == [True, False, True]
    action = ZitadelQuestion(_ADA, ZitadelAction("x"), ZitadelObjectRef("a", "1"))
    assert code_of(lambda: permissions.decide([action])) == "config_invalid"

    class Odd:
        def decide(self, asked):  # type: ignore[no-untyped-def]
            return [ZitadelAnswer("yes") for _ in asked]  # type: ignore[arg-type]

    assert not ZitadelPermissions([Odd()]).decide([action])[0].allowed


def test_ARoleNeedsATeam() -> None:
    nobody = ZitadelPrincipal(kind="user", id="bo", roles={"admin": ["t"]})
    answer = ZitadelPermissions().decide([ZitadelQuestion(nobody, ZitadelRole("admin"))])
    assert not answer[0].allowed
    named = ZitadelQuestion(nobody, ZitadelRole("admin"), team="t")
    assert ZitadelPermissions().decide([named])[0].allowed


class _Allowing:
    def decide(self, questions: Any) -> list[ZitadelAnswer]:
        return [ZitadelAnswer(True) for _ in questions]


class _Silent:
    def decide(self, questions: Any) -> list[ZitadelAnswer]:
        return []


def test_DecideGivesAnActionToTheOwnDecider() -> None:
    question = ZitadelQuestion(_ADA, ZitadelAction("edit"), ZitadelObjectRef("document", "42"))
    assert ZitadelPermissions([_Allowing()]).decide([question]) == [ZitadelAnswer(True)]


def test_DecideRefusesWhenADeciderAnswersNothing() -> None:
    question = ZitadelQuestion(_ADA, ZitadelAction("read"))
    assert code_of(lambda: ZitadelPermissions([_Silent()]).decide([question])) == "server_refused"


def test_ScopeDeciderRefusesARoleQuestion() -> None:
    question = ZitadelQuestion(_ADA, ZitadelRole("admin"))
    assert code_of(lambda: ZitadelScopeDecider().decide([question])) == "config_invalid"


def test_ActionRefusesAnEmptyName() -> None:
    assert code_of(lambda: ZitadelAction.from_string("")) == "config_invalid"


def test_ObjectRefRefusesAnEmptyType() -> None:
    assert code_of(lambda: ZitadelObjectRef("", "1")) == "config_invalid"


def test_ARoleOfNoTeamIsDenied() -> None:
    nobody = ZitadelPrincipal(kind="user", id="bo", roles={"admin": []})
    answer = ZitadelPermissions().decide([ZitadelQuestion(nobody, ZitadelRole("admin"))])
    assert not answer[0].allowed
