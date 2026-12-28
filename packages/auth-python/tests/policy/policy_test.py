from typing import Any

import pytest
import vectors

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.policy.policy import arg, coaz, create, parse_policy, roles, scopes

_FILE = vectors.load("policy")
_NAMES = {"visibleToEveryone": "visible_to_everyone"}


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_PolicyVectors(case: dict) -> None:
    def text(value: Any) -> str:
        return arg(value["arg"]) if isinstance(value, dict) else value

    def evaluation(one: dict) -> dict:
        resource = one["resource"]
        out = {
            "action": {"name": one["action"]},
            "resource": {"type": resource["type"], "id": text(resource["id"])},
        }
        return {**out, **({"context": one["context"]} if "context" in one else {})}

    helper = case.get("helper") or {}
    if "create" in case:
        fields = {_NAMES.get(k, k): v for k, v in case["create"].items()}
        if "coaz" in fields:
            fields["coaz"] = [evaluation(one) for one in fields["coaz"]]
        assert create(**fields) == case["meta"]
    if "roles" in helper:
        assert roles(*helper["roles"]) == case["meta"]
    elif "scopes" in helper:
        assert scopes(*helper["scopes"]) == case["meta"]
    elif "coaz" in helper:
        assert coaz(*[text(one) for one in helper["coaz"]]) == case["meta"]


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


def test_RuleWritesTheVisibility() -> None:
    for everyone in (True, False):
        want = {"com.zitadel/access": {"visibleToEveryone": everyone}}
        assert create(visible_to_everyone=everyone) == want


def test_RuleWritesTheProof() -> None:
    assert create(proof="dpop") == {"com.zitadel/access": {"proof": "dpop"}}
    assert parse_policy(create(proof="dpop")["com.zitadel/access"]).proof == "dpop"
    for bad in ("mtls", "", "DPoP", True):
        with pytest.raises(ZitadelAuthError):
            parse_policy({"proof": bad})
    with pytest.raises(ZitadelAuthError):
        parse_policy({"public": True, "proof": "dpop"})
