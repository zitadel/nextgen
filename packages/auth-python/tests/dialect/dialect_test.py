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
