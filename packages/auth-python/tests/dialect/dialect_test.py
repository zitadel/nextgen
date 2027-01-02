import json
import time

import pytest

from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.dialect.dialect import (
    ZitadelExpectation,
    ZitadelPrincipalKind,
    ZitadelV4Dialect,
    ZitadelV5Dialect,
    check_expectation,
)
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelRole, ZitadelScope
from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.testkit.issuer import fake_signer

_FILE = {
    "cases": [
        {
            "name": "v4 user",
            "dialect": "v4",
            "claims": {
                "sub": "1",
                "client_id": "2@shop",
                "amr": ["pwd"],
                "urn:zitadel:iam:user:resourceowner:id": "acme",
                "urn:zitadel:iam:org:project:roles": {
                    "admin": {"acme": "acme.example.com"},
                    "reader": {"other": "other.example.com"},
                },
            },
            "kind": "user",
            "team": "acme",
            "roles": {"admin": ["acme"], "reader": ["other"]},
        },
        {
            "name": "v4 token without login claims",
            "dialect": "v4",
            "claims": {"sub": "1", "client_id": "2@shop"},
            "kind": "service",
            "team": "",
            "roles": {},
        },
        {
            "name": "v4 introspected machine",
            "dialect": "v4",
            "claims": {
                "sub": "3",
                "client_id": "job",
                "username": "job",
                "amr": ["pwd"],
                "auth_time": 1700000000,
            },
            "kind": "service",
            "team": "",
            "roles": {},
        },
        {
            "name": "client credentials",
            "dialect": "v4",
            "claims": {"sub": "job", "client_id": "job", "amr": ["pwd"]},
            "kind": "service",
            "team": "",
            "roles": {},
        },
        {
            "name": "v4 signed token of a person",
            "dialect": "v4",
            "claims": {"sub": "1", "client_id": "2", "aud": ["9", "2", "7"]},
            "kind": "user",
            "team": "",
            "roles": {},
        },
        {
            "name": "v4 signed token of a machine",
            "dialect": "v4",
            "claims": {"sub": "3", "client_id": "job", "aud": ["7"]},
            "kind": "service",
            "team": "",
            "roles": {},
        },
        {
            "name": "v4 personal access token",
            "dialect": "v4",
            "claims": {
                "sub": "405716508086960131",
                "aud": ["405716530299404291", "405716530249072643"],
            },
            "kind": "service",
            "team": "",
            "roles": {},
        },
        {
            "name": "v4 jwt-bearer machine",
            "dialect": "v4",
            "claims": {
                "sub": "405716508086960131",
                "client_id": "api-user",
                "username": "api-user",
                "aud": ["405716530249072643"],
                "auth_time": 1798321896,
            },
            "kind": "service",
            "team": "",
            "roles": {},
        },
        {
            "name": "v5 user with roles",
            "dialect": "v5",
            "claims": {
                "sub": "u1",
                "client_id": "app",
                "sid": "z1",
                "team_id": "acme",
                "roles": ["admin", "reader"],
            },
            "kind": "user",
            "team": "acme",
            "roles": {"admin": ["acme"], "reader": ["acme"]},
        },
        {
            "name": "v5 service",
            "dialect": "v5",
            "claims": {"sub": "svc", "client_id": "svc", "team_id": "acme", "roles": ["writer"]},
            "kind": "service",
            "team": "acme",
            "roles": {"writer": ["acme"]},
        },
        {
            "name": "v5 service with its client in the audience",
            "dialect": "v5",
            "claims": {"sub": "svc-id", "client_id": "job", "aud": ["job"]},
            "kind": "service",
            "team": "",
            "roles": {},
        },
    ]
}


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_Name(case: dict) -> None:
    dialect = ZitadelV4Dialect() if case["dialect"] == "v4" else ZitadelV5Dialect()
    principal = dialect.principal(case["claims"])
    assert principal.kind == case["kind"]
    assert (principal.team or "") == (case["team"] or "")
    assert sorted(str(r) for r in principal.roles()) == sorted(case["roles"])
    for role, teams in case["roles"].items():
        for team in teams:
            assert principal.has_role(ZitadelRole.from_string(role), team)


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_NameHasNoOtherRole(case: dict) -> None:
    principal = (ZitadelV4Dialect() if case["dialect"] == "v4" else ZitadelV5Dialect()).principal(
        case["claims"]
    )
    for team in [t for teams in case["roles"].values() for t in teams]:
        for role in principal.roles(team):
            assert team in case["roles"][str(role)]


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


@pytest.mark.parametrize(
    "claims",
    [
        {"sub": "job", "client_id": "job", "auth_time": 1},
        {"sub": "123", "client_id": "job"},
    ],
    ids=lambda claims: str(claims),
)
def test_TakesJForAService(claims: dict) -> None:
    assert _V4.principal(claims, None).kind == "service"


def test_ServiceIsNeverTakenForAUser() -> None:
    for claims in ({"sub": "m", "client_id": "m", "auth_time": 1}, {"sub": "m"}):
        assert _V4.principal(claims, None).kind == "service"


def test_KnowsAServiceTokenAndRefusesATokenWithoutASubject() -> None:
    assert _V4.principal({"sub": "s", "client_id": "s"}, None).kind == "service"
    with pytest.raises(ZitadelAuthError) as raised:
        _V4.principal({}, None)
    assert raised.value.code == "token_invalid"


def test_AnIntrospectedMachineIsNotAUser() -> None:
    claims = {"sub": "1", "client_id": "bot", "username": "bot", "amr": ["pwd"], "auth_time": 1}
    assert _V4.principal(claims, None).kind == "service"


@pytest.mark.parametrize(
    ("claims", "kind"),
    [
        ({"sub": "1", "client_id": "2@shop", "username": "ada"}, "user"),
        ({"sub": "job", "client_id": "job", "sid": "s"}, "service"),
    ],
    ids=["a person", "a subject with a session"],
)
def test_AnIntrospectedTokenIsKindByItsSubject(claims: dict, kind: str) -> None:
    login = {"amr": ["pwd"], "auth_time": 1_700_000_000}
    assert _V4.principal({**claims, **login}, None).kind == kind


def test_ReadsNoRoleOfAnotherProjectAndKeepsTheTokenOutOfTheJSON() -> None:
    claims = {"sub": "u", "urn:zitadel:iam:org:project:999:roles": {"owner": {"t1": "x"}}}
    found = _V4.principal(claims, ZitadelAccessToken("secret-token"))
    assert not found.has_role(ZitadelRole("owner"))
    assert "secret-token" not in json.dumps(found.to_dict())


def test_AUsernameEqualToTheClientKeepsASessionAUser() -> None:
    claims = {"sub": "1", "client_id": "ada", "username": "ada", "sid": "s"}
    assert _V4.principal(claims, None).kind == "user"


def test_ASignedV4TokenIsAUserOnlyWithTheApplicationInItsAudience() -> None:
    claims = {"sub": "1", "client_id": "app", "aud": ["app"]}
    assert _V4.principal(claims, None).kind == "user"
    assert _V4.principal({**claims, "aud": ["api"]}, None).kind == "service"
    assert _V5.principal(claims, None).kind == "service"


@pytest.mark.parametrize(
    "claims",
    [
        {"sub": "1", "client_id": "2"},
        {"sub": "job", "client_id": "job", "aud": ["job"]},
        {"sub": "1", "aud": ["7"]},
    ],
    ids=["no audience", "own name is the sub", "no client_id, no login"],
)
def test_ASignedV4TokenWithoutALoginIsAService(claims: dict) -> None:
    assert _V4.principal(claims, None).kind == "service"


def test_Scopes() -> None:
    v4 = [str(s) for s in _V4.scopes("t", "i", ["p"])]
    assert "urn:zitadel:iam:org:id:t" in v4 and "urn:zitadel:iam:org:project:id:p:aud" in v4
    assert [str(s) for s in _V5.scopes("t", "i")] == ["team:t", "idp:i"]
    assert not _V5.scopes(None, None)


def test_NeedsAnIssuerAndAnAudience() -> None:
    check_expectation(ZitadelExpectation("https://i", ("a",)))
    for want in (ZitadelExpectation("", ("a",)), ZitadelExpectation("i", ())):
        with pytest.raises(ZitadelAuthError) as raised:
            check_expectation(want)
        assert raised.value.setting == "expectation"


@pytest.mark.parametrize(
    ("claims", "accepted"),
    [
        ({"iss": "i", "aud": "a"}, True),
        ({"iss": "i", "aud": ["x", "a"]}, True),
        ({"iss": "i", "aud": "a/"}, False),
        ({"iss": "i/", "aud": "a"}, False),
        ({"iss": "i"}, False),
    ],
)
def test_MatchesJS(claims: dict, accepted: bool) -> None:
    signer = fake_signer()
    token = ZitadelJwt().sign({**claims, "exp": int(time.time()) + 60}, signer)
    try:
        ZitadelJwt().verify(token, lambda kid: [signer.public_key()], issuer="i", audiences=["a"])
        taken = True
    except ZitadelAuthError:
        taken = False
    assert taken is accepted


@pytest.mark.parametrize(
    ("claims", "kind"),
    [
        ({"sub": "1", "client_id": "2", "aud": ["9", "2", "7"]}, "user"),
        ({"sub": "3", "client_id": "job", "aud": ["7"]}, "service"),
        ({"sub": "1", "client_id": "2"}, "service"),
        ({"sub": "job", "client_id": "job", "aud": ["job"]}, "service"),
        ({"sub": "1", "aud": ["7"]}, "service"),
        (
            {
                "sub": "3",
                "client_id": "job",
                "username": "job",
                "amr": ["pwd"],
                "auth_time": 1_700_000_000,
            },
            "service",
        ),
        (
            {
                "sub": "1",
                "client_id": "2@shop",
                "username": "ada",
                "amr": ["pwd"],
                "auth_time": 1_700_000_000,
            },
            "user",
        ),
        (
            {
                "sub": "1",
                "client_id": "ada",
                "username": "ada",
                "sid": "s",
                "amr": ["pwd"],
                "auth_time": 1_700_000_000,
            },
            "user",
        ),
        (
            {
                "sub": "job",
                "client_id": "job",
                "sid": "s",
                "amr": ["pwd"],
                "auth_time": 1_700_000_000,
            },
            "service",
        ),
    ],
    ids=[
        "person",
        "machine",
        "no audience",
        "own name is the sub",
        "no client_id, no login",
        "a machine",
        "a person",
        "a session",
        "a subject with a session",
    ],
)
def test_Reads(claims: dict, kind: str) -> None:
    assert _V4.principal(claims, None).kind == kind


def test_ReadsRolesWithTheirOrganizations() -> None:
    found = _V4.principal(
        {
            "sub": "u",
            "auth_time": 10,
            "scope": "a b",
            "act": {"sub": "boss"},
            "urn:zitadel:iam:user:resourceowner:id": "t1",
            "urn:zitadel:iam:org:project:roles": {"admin": {"t2": "x"}},
        },
        None,
    )
    admin = ZitadelRole("admin")
    assert found.kind == "user" and found.team == "t1" and found.actor == "boss"
    assert found.has_role(admin, "t2") and not found.has_role(admin, "t1")
    assert found.has_scope(ZitadelScope("b"))
    assert not found.holds(admin)
    assert found.with_team("t2").holds(admin)


def test_BuildsTheScopesOfATeamAProviderAndAProject() -> None:
    scopes = [str(s) for s in _V4.scopes("t", "i", ["p"])]
    assert "urn:zitadel:iam:org:id:t" in scopes
    assert "urn:zitadel:iam:org:idp:id:i" in scopes
    assert "urn:zitadel:iam:org:project:id:p:aud" in scopes


def test_AddsNoScopeOnV5WithoutATeam() -> None:
    assert _V5.scopes(None, None) == ()


def test_UsesTeamClaimsAndScopes() -> None:
    assert [str(s) for s in _V5.scopes("t", None)] == ["team:t"]
    found = _V5.principal({"sub": "u", "sid": "s", "team_id": "t", "roles": ["r"]}, None)
    assert found.has_role(ZitadelRole("r"), "t")


@pytest.mark.parametrize(
    ("claims", "kind"),
    [
        ({"sub": "1", "client_id": "2", "aud": ["2", "7"]}, ZitadelPrincipalKind.USER),
        (
            {"sub": "1", "client_id": "job", "aud": ["7"], "delegation_id": "d"},
            ZitadelPrincipalKind.USER,
        ),
        (
            {"sub": "job", "client_id": "job", "aud": ["7"], "delegation_id": "d"},
            ZitadelPrincipalKind.SERVICE,
        ),
        (
            {"sub": "1", "client_id": "job", "aud": ["7"], "delegation_id": ""},
            ZitadelPrincipalKind.SERVICE,
        ),
        ({"sub": "1", "client_id": "job", "aud": ["7"]}, ZitadelPrincipalKind.SERVICE),
    ],
)
def test_ANextgenPersonIsAUserWithItsAudienceOrADelegation(claims: dict, kind: str) -> None:
    assert ZitadelV5Dialect().principal(claims).kind == kind


def test_DoesNotReadADelegationAsAPersonInV4() -> None:
    claims = {"sub": "1", "client_id": "job", "aud": ["7"], "delegation_id": "d"}
    assert ZitadelV4Dialect().principal(claims).kind == ZitadelPrincipalKind.SERVICE
