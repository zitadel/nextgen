import json
from typing import Any

import pytest
from mcp_server import Recording, Server, World, call, guarded, names, rpc

from zitadel_auth.authzen.expression import ZitadelCelSubset
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.policy.coaz import COAZ_KEY, coaz_questions, fill_coaz
from zitadel_auth.policy.policy import arg, coaz

_FILE = {
    "token": {"sub": "ada", "aud": ["x"]},
    "params": {"name": "refund", "arguments": {"invoiceId": "7", "amount": 2}},
    "expressions": [
        {"expression": "token.sub", "value": "ada"},
        {"expression": "params.arguments.invoiceId", "value": "7"},
        {"expression": "params.arguments.amount", "value": 2},
        {"expression": "params.name", "value": "refund"},
        {"expression": "'text'", "value": "text"},
        {"expression": "12", "value": 12},
        {"expression": "true", "value": True},
        {"expression": "token.?client_id", "absent": True},
    ],
    "refused": [
        "token.client_id",
        "size(token.sub)",
        "token.sub + 'a'",
        "other.x",
        "token",
        "params.arguments.invoiceId.more",
    ],
    "mapping": {
        "net.openid.authzen/coaz-mcp": {
            "evaluation": {
                "subject": {"type": "identity", "id": "$token.sub"},
                "action": {"name": "can_refund"},
                "resource": {"type": "invoice", "id": "$params.arguments.invoiceId"},
                "context": {
                    "agent": "$token.?nothing",
                    "amount": "$params.arguments.amount",
                    "literal": "$$5",
                },
            }
        }
    },
    "evaluation": {
        "subject": {"type": "identity", "id": "ada"},
        "action": {"name": "can_refund"},
        "resource": {"type": "invoice", "id": "7"},
        "context": {"amount": 2, "literal": "$5"},
    },
}

_INPUT = {"token": _FILE["token"], "params": _FILE["params"]}


def test_CoazVectors() -> None:
    for one in _FILE["expressions"]:
        found = ZitadelCelSubset().evaluate("$" + one["expression"].removeprefix("$"), _INPUT)
        assert found.present == ("value" in one), one
        if found.present:
            assert found.value == one["value"], one
    for expression in _FILE["refused"]:
        with pytest.raises(ZitadelAuthError):
            ZitadelCelSubset().evaluate("$" + expression.removeprefix("$"), _INPUT)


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


def _asked(id: Any) -> str:
    mapping = {
        "action": {"name": "read"},
        "resource": {"type": "doc", "id": "$params.arguments.id"},
    }
    values = {"token": {"sub": "ada"}, "params": {"arguments": {"id": id}}}
    return str(fill_coaz(mapping, values).resource.id)


@pytest.mark.parametrize(
    ("id", "text"),
    [(42, "42"), (-7, "-7"), (1.0, "1"), (9_007_199_254_740_991, "9007199254740991")],
)
def test_AuthorizesAWholeNumber(id: Any, text: str) -> None:
    assert _asked(id) == text


@pytest.mark.parametrize("id", [1.5, 1e-7, 9_007_199_254_740_992, 1e21, 1e30])
def test_RefusesANumberThatIsNoExactID(id: Any) -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        _asked(id)


class _Down:
    def evaluate(self, questions: Any) -> Any:
        raise RuntimeError("down")


@pytest.mark.parametrize(
    ("method", "params", "kind"),
    [("tools/call", {"name": "plain"}, "tool"), ("tools/list", {}, "mcp_server")],
)
def test_TheDefaultQuestionIsAskedForAListedMethod(method: str, params: dict, kind: str) -> None:
    policy = Recording()
    world = guarded(policy)
    world.send(world.token(), rpc(method, params))
    assert (policy.seen[-1].action, policy.seen[-1].resource.type) == (method, kind)


def test_AFailingDecisionPointGivesMinus32603() -> None:
    world = guarded(_Down())
    body = json.loads(world.send(world.token(), call("plain")).body)
    assert body["error"] == {"code": -32603, "message": "permission_missing"}


def test_AnUnnamedMethodIsRefused() -> None:
    policy = Recording()
    world = guarded(policy)
    body = json.loads(world.send(world.token(), rpc("other/thing")).body)
    assert body["error"]["code"] == -32001 and policy.seen == []


def test_APingIsNotAsked() -> None:
    policy = Recording()
    world = guarded(policy)
    world.send(world.token(), rpc("ping"))
    assert policy.seen == []


def test_NineteenSubscriptionsAreAskedWithTheNotifications() -> None:
    policy = Recording()
    world = guarded(policy)
    uris = ["file:///mapped"] * 19
    params = {"notifications": {"resourceSubscriptions": uris}}
    response = world.send(world.token("low"), rpc("subscriptions/listen", params))
    assert response.status == 200
    asked = [one for one in policy.seen if one.action == "subscriptions/listen"]
    assert len(asked[0].context["notifications"]["resourceSubscriptions"]) == 19


def test_AnonymousListingOffNeedsATokenNextToADecisionPoint() -> None:
    world = guarded(Recording(), anonymous_listing=False)
    assert world.send("", rpc("tools/list")).status == 401
