import pytest
import vectors

from zitadel_auth.authzen.expression import cel_subset
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.policy.coaz import COAZ_KEY, coaz_questions, fill_coaz

_FILE = vectors.load("coaz")
_INPUT = {"token": _FILE["token"], "params": _FILE["params"]}


def test_CoazVectors() -> None:
    for one in _FILE["expressions"]:
        found = cel_subset.evaluate("$" + one["expression"].removeprefix("$"), _INPUT)
        assert found.present == ("value" in one), one
        if found.present:
            assert found.value == one["value"], one
    for expression in _FILE["refused"]:
        with pytest.raises(ZitadelAuthError):
            cel_subset.evaluate("$" + expression.removeprefix("$"), _INPUT)


def test_CoazMappingVectors() -> None:
    [one] = coaz_questions(_FILE["mapping"][COAZ_KEY])
    found = fill_coaz(one, _INPUT)
    assert {
        "subject": {"type": found.subject.type, "id": found.subject.id},
        "action": {"name": found.action},
        "resource": {"type": found.resource.type, "id": found.resource.id},
        "context": dict(found.context),
    } == _FILE["evaluation"]
