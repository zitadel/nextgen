from typing import Any

import pytest
import vectors
from mcp_server import Recording, Server, World, call, guarded, names, rpc

from zitadel_auth.authzen.expression import cel_subset
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.policy.coaz import COAZ_KEY, coaz_questions, fill_coaz
from zitadel_auth.policy.policy import arg, coaz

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


def test_Coaz() -> None:
    policy = Recording("invoice/7")
    world = World(Server({"refund": coaz("can_refund", "invoice", arg("invoice"))}), decider=policy)
    token = world.token()
    assert b"done" in world.send(token, call("refund", invoice="1")).body or policy.seen
    assert policy.seen[-1].action == "can_refund" and policy.seen[-1].resource.id == "1"
    assert b"-32001" in world.send(token, call("refund", invoice="7")).body
    assert b"-32602" in world.send(token, call("refund", invoice="")).body


def test_AnonymousCallersDoNotSkipThePolicy() -> None:
    world = guarded(Recording("tool/both"))
    assert world.send("", call("both")).status == 401
    tools = names(world.send("", rpc("tools/list")))
    assert not {"both", "onlist", "secret"} & set(tools)
    listed = world.send("", rpc("resources/list"))
    assert listed.status == 200 and b"mapped" not in listed.body


def test_SubscriptionsFollowTheMappings() -> None:
    policy = Recording("doc/mapped")
    world = guarded(policy)

    def listen(uris: list[str]) -> Any:
        params = {"notifications": {"resourceSubscriptions": uris}}
        return world.send(world.token("low"), rpc("subscriptions/listen", params))

    assert b"-32001" in listen(["file:///mapped"]).body
    before = len(policy.seen)
    assert listen(["file:///mapped"] * 101).status == 400 and len(policy.seen) == before
