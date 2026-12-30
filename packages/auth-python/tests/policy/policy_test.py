from typing import Any

import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.policy.policy import create, parse_policy, roles, scopes

_FILE = {
    "description": "What the policy helpers put in _meta. Each helper case must equal create with "
    "the same fields.",
    "cases": [
        {
            "name": "roles",
            "helper": {"roles": ["admin"]},
            "meta": {"com.zitadel/access": {"roles": ["admin"]}},
        },
        {
            "name": "scopes",
            "helper": {"scopes": ["todos:read", "todos:write"]},
            "meta": {"com.zitadel/access": {"scopes": ["todos:read", "todos:write"]}},
        },
        {
            "name": "create public",
            "create": {"public": True},
            "meta": {"com.zitadel/access": {"public": True}},
        },
        {
            "name": "create with callers and visibility",
            "create": {"scopes": ["a"], "callers": ["user"], "visibleToEveryone": True},
            "meta": {
                "com.zitadel/access": {
                    "scopes": ["a"],
                    "callers": ["user"],
                    "visibleToEveryone": True,
                }
            },
        },
        {"name": "create with nothing", "create": {}, "meta": {}},
    ],
}

_NAMES = {"visibleToEveryone": "visible_to_everyone"}


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_Name(case: dict) -> None:
    helper = case.get("helper") or {}
    if "create" in case:
        fields = {_NAMES.get(k, k): v for k, v in case["create"].items()}
        assert create(**fields) == case["meta"]
    if "roles" in helper:
        assert roles(*helper["roles"]) == case["meta"]
    elif "scopes" in helper:
        assert scopes(*helper["scopes"]) == case["meta"]


def test_ParseRule() -> None:
    rule = parse_policy(create(roles=["admin"], callers=["service"])["com.zitadel/access"])
    assert rule.roles == ("admin",) and rule.callers == ("service",)
    for value in (
        {"rols": ["a"]},
        {"public": "false"},
        {"roles": [""]},
        {"login": {"maxAgeSeconds": 0}},
        {"callers": []},
        {"callers": ["robot"]},
        {"public": True, "roles": ["a"]},
        "public",
        None,
    ):
        with pytest.raises(ZitadelAuthError):
            parse_policy(value)


@pytest.mark.parametrize(
    "value",
    [
        {"public": True, "scopes": ["a"]},
        {"visibleToEveryone": "yes"},
        {"public": True, "visibleToEveryone": True},
        {"public": "false"},
        {"other": 1},
        {"scopes": [""]},
        {"callers": []},
        {"callers": ["robot"]},
        {"login": {"maxAgeSeconds": 0}},
        {"team": {"name": "x"}},
        "text",
    ],
)
def test_RefusesTheMalformedRule(value: Any) -> None:
    with pytest.raises(ZitadelAuthError):
        parse_policy(value)


def test_WritesTheWireForm() -> None:
    assert create(roles=["admin"], team={"argument": "team_id"}) == {
        "com.zitadel/access": {"roles": ["admin"], "team": {"argument": "team_id"}}
    }


def test_RuleWritesTheVisibility() -> None:
    for everyone in (True, False):
        want = {"com.zitadel/access": {"visibleToEveryone": everyone}}
        assert create(visible_to_everyone=everyone) == want


def test_WritesAndReadsIt() -> None:
    written = create(proof="dpop")
    assert written == {"com.zitadel/access": {"proof": "dpop"}}
    assert parse_policy(written["com.zitadel/access"]).proof == "dpop"


@pytest.mark.parametrize("proof", ["mtls", "", "DPoP", True, None])
def test_RefusesTheProof(proof: Any) -> None:
    with pytest.raises(ZitadelAuthError):
        parse_policy({"proof": proof})


def test_RefusesAPublicRuleWithAProof() -> None:
    with pytest.raises(ZitadelAuthError):
        parse_policy({"public": True, "proof": "dpop"})
