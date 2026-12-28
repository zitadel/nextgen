import pytest

from zitadel_auth.dialect.dialect import (
    ZitadelExpectation,
    ZitadelV4Dialect,
    ZitadelV5Dialect,
    check_expectation,
)
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelRole
import pytest
import vectors

from zitadel_auth.dialect.dialect import ZitadelV4Dialect, ZitadelV5Dialect
from zitadel_auth.identifier.identifier import ZitadelRole

_FILE = vectors.load("roles")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_RoleVectors(case: dict) -> None:
    dialect = ZitadelV4Dialect() if case["dialect"] == "v4" else ZitadelV5Dialect()
    principal = dialect.principal(case["claims"])
    assert principal.kind == case["kind"]
    assert (principal.team or "") == (case["team"] or "")
    assert sorted(str(r) for r in principal.roles()) == sorted(case["roles"])
    for role, teams in case["roles"].items():
        for team in teams:
            assert principal.has_role(ZitadelRole.from_string(role), team)


_V4 = ZitadelV4Dialect()
_V5 = ZitadelV5Dialect()


def test_V4Principal() -> None:
    claims = {
        "sub": "ada",
        "auth_time": 1,
        "scope": "a b",
        "act": {"sub": "boss"},
        "urn:zitadel:iam:user:resourceowner:id": "t",
        "urn:zitadel:iam:org:project:roles": {"admin": {"t": "d"}, "x": {"u": "d"}},
    }
    found = _V4.principal(claims, None)
    assert found.kind == "user" and found.team == "t" and found.actor == "boss"
    assert found.holds(ZitadelRole("admin")) and not found.holds(ZitadelRole("x"))


def test_V5Principal() -> None:
    found = _V5.principal({"sub": "ada", "team_id": "t", "roles": ["admin"], "sid": "s"}, None)
    assert found.kind == "user" and found.holds(ZitadelRole("admin"))
    assert not _V5.principal({"sub": "ada", "roles": ["a"]}, None).holds(ZitadelRole("a"))


def test_ServiceIsNeverTakenForAUser() -> None:
    for claims in ({"sub": "m", "client_id": "m", "auth_time": 1}, {"sub": "m"}):
        assert _V4.principal(claims, None).kind == "service"


def test_AnIntrospectedMachineIsNotAUser() -> None:
    claims = {"sub": "1", "client_id": "bot", "username": "bot", "amr": ["pwd"], "auth_time": 1}
    assert _V4.principal(claims, None).kind == "service"


def test_ASignedV4TokenIsAUserOnlyWithTheApplicationInItsAudience() -> None:
    claims = {"sub": "1", "client_id": "app", "aud": ["app"]}
    assert _V4.principal(claims, None).kind == "user"
    assert _V4.principal({**claims, "aud": ["api"]}, None).kind == "service"
    assert _V5.principal(claims, None).kind == "service"


def test_Scopes() -> None:
    v4 = [str(s) for s in _V4.scopes("t", "i", ["p"])]
    assert "urn:zitadel:iam:org:id:t" in v4 and "urn:zitadel:iam:org:project:id:p:aud" in v4
    assert [str(s) for s in _V5.scopes("t", "i")] == ["team:t", "idp:i"]
    assert not _V5.scopes(None, None)


def test_Expectation() -> None:
    check_expectation(ZitadelExpectation("https://i", ("a",)))
    for want in (ZitadelExpectation("", ("a",)), ZitadelExpectation("i", ())):
        with pytest.raises(ZitadelAuthError):
            check_expectation(want)
