from helpers import code_of

from zitadel_auth.dialect.dialect import ZitadelPrincipal
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.permission.permission import (
    ZitadelAction,
    ZitadelAnswer,
    ZitadelObjectRef,
    ZitadelPermissions,
    ZitadelQuestion,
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
