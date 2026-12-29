import json
from typing import Any

import pytest
from mcp_server import Recording, Server, World, call, guarded, names, rpc

from zitadel_auth.authzen.expression import ZitadelCelSubset
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.policy.coaz import COAZ_KEY, fill_coaz
from zitadel_auth.policy.policy import arg, coaz, create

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


class _Down:
    def evaluate(self, questions: Any) -> Any:
        raise RuntimeError("down")


@pytest.mark.parametrize("case", _FILE["expressions"], ids=lambda c: c["expression"])
def test_Expression(case: dict) -> None:
    found = ZitadelCelSubset().evaluate("$" + case["expression"].removeprefix("$"), _INPUT)
    assert found.present == ("value" in case), case
    if found.present:
        assert found.value == case["value"], case


@pytest.mark.parametrize("expression", _FILE["refused"])
def test_Refuses(expression: str) -> None:
    with pytest.raises(ZitadelAuthError):
        ZitadelCelSubset().evaluate("$" + expression.removeprefix("$"), _INPUT)


def test_AsksTheDecisionPointAsTheSharedMappingSays() -> None:
    policy = Recording()
    world = World(Server({"refund": _FILE["mapping"]}), decider=policy)
    assert world.send(world.token("ada"), call("refund", invoiceId="7", amount=2)).status == 200
    [found] = policy.seen
    assert {
        "subject": {"type": found.subject.type, "id": found.subject.id},
        "action": {"name": found.action},
        "resource": {"type": found.resource.type, "id": found.resource.id},
        "context": dict(found.context),
    } == _FILE["evaluation"]


def test_AsksTheDeclaredMappingOfAToolFilledFromTheCall() -> None:
    by = {"agent": "$token.?missing", "sub": "$token.sub"}
    mapping = create(
        coaz=[
            {
                "action": {"name": "refund"},
                "resource": {"type": "invoice", "id": arg("invoice")},
                "context": {"by": by},
            },
            {
                "action": {"name": "audit"},
                "resource": {"type": "invoice", "id": arg("invoice")},
                "context": {"by": by},
            },
        ]
    )
    policy = Recording("invoice/7")
    world = World(Server({"refund": mapping}), decider=policy)
    token = world.token()
    assert world.send(token, call("refund", invoice="i1")).status == 200
    assert [one.action for one in policy.seen] == ["refund", "audit"]
    assert [one.resource.id for one in policy.seen] == ["i1", "i1"]
    assert dict(policy.seen[0].context) == {"by": {"sub": policy.seen[0].subject.id}}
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


@pytest.mark.parametrize(
    ("method", "params", "kind"),
    [
        ("tools/call", {"name": "plain"}, "tool"),
        ("tools/list", {}, "mcp_server"),
        ("prompts/get", {"name": "$token.sub"}, None),
    ],
)
def test_AsksTheDefaultQuestionOf(method: str, params: dict, kind: str | None) -> None:
    policy = Recording()
    world = guarded(policy)
    world.send(world.token(), rpc(method, params))
    if kind is None:
        assert policy.seen == []
    else:
        assert (policy.seen[0].action, policy.seen[0].resource.type) == (method, kind)


@pytest.mark.parametrize(
    ("engine", "code"),
    [(Recording("tool/plain"), -32001), (_Down(), -32603)],
)
def test_Answers(engine: Any, code: int) -> None:
    world = guarded(engine)
    body = json.loads(world.send(world.token(), call("plain")).body)
    assert body["error"] == {"code": code, "message": "permission_missing"}


def test_AnswersAMappingThatCannotBeFilledWith32602() -> None:
    policy = Recording()
    world = World(Server({"refund": coaz("can_refund", "invoice", arg("invoice"))}), decider=policy)
    body = json.loads(world.send(world.token(), call("refund")).body)
    assert body["error"]["code"] == -32602
    assert policy.seen == []


def test_RefusesAMethodThatTheBindingDoesNotNameAndSkipsPings() -> None:
    policy = Recording()
    world = guarded(policy)
    body = json.loads(world.send(world.token(), rpc("other/thing")).body)
    assert body["error"]["code"] == -32001 and policy.seen == []
    world.send(world.token(), rpc("ping"))
    assert policy.seen == []
    world.send("", rpc("tools/list"))
    assert policy.seen == []


def test_RefusesAMalformedMapping() -> None:
    world = World(Server({"policy": {COAZ_KEY: {}}}), decider=Recording())
    assert world.send(world.token(), call("policy")).status == 500


def test_AsksAboutTheURIThatTheSDKServes() -> None:
    policy = Recording()
    world = guarded(policy)
    world.send(world.token(), rpc("resources/read", {"uri": "file:///docs/x y"}))
    assert [one.resource.id for one in policy.seen] == ["file:///docs/x%20y"]


def test_AsksAboutBothFormsOfASubscribedURI() -> None:
    policy = Recording()
    world = guarded(policy)
    world.send(world.token(), rpc("resources/subscribe", {"uri": "file:///docs/x y"}))
    assert [one.resource.id for one in policy.seen] == [
        "file:///docs/x y",
        "file:///docs/x%20y",
    ]


def test_DeclaresAMappingWithTheCallerAsTheSubject() -> None:
    meta = coaz("read", "doc", "1")
    assert meta[COAZ_KEY]["evaluation"]["subject"]["id"] == "$token.sub"


def test_RefusesAMappingThatHasNoResource() -> None:
    with pytest.raises(ZitadelAuthError) as refused:
        create(coaz=[{"action": {"name": "read"}}])
    assert refused.value.code == "config_invalid"


def test_NeedsATokenForAMappedToolWhenADecisionPointDecides() -> None:
    world = guarded(Recording("tool/both"))
    assert world.send("", call("both")).status == 401


@pytest.mark.parametrize(
    ("method", "expected"),
    [
        ("tools/list", ["open", "plain"]),
        ("prompts/list", []),
        ("resources/list", []),
        (
            "resources/templates/list",
            ["doc://{+path}", "file:///docs/{+name}", "file:///items/{name}", "note://{id}"],
        ),
    ],
)
def test_AnswersWithoutATokenNextToADecisionPoint(method: str, expected: list[str]) -> None:
    policy = Recording()
    world = guarded(policy)
    assert names(world.send("", rpc(method))) == expected
    assert policy.seen == []


def test_ListsToACallerWithoutATokenAlsoWhatIsVisibleToEveryone() -> None:
    world = guarded(Recording(), visible_to_everyone=True)
    assert names(world.send("", rpc("tools/list"))) == [
        "both",
        "onlist",
        "open",
        "plain",
        "secret",
    ]


def test_NeedsATokenForAListWhenAnonymousListingIsOffNextToADecisionPoint() -> None:
    world = guarded(Recording(), anonymous_listing=False)
    assert world.send("", rpc("tools/list")).status == 401


def test_LetsAPublicToolWithoutAMappingStayOpenNextToADecisionPoint() -> None:
    world = guarded(Recording("tool/open"))
    response = world.send("", call("open"))
    assert response.status == 200 and b"open" in response.body


def test_Takes19SubscriptionsWithTheNotificationsAndTheMappingInTheQuestions() -> None:
    policy = Recording()
    world = guarded(policy)
    uris = ["file:///mapped"] * 19
    params = {"notifications": {"resourceSubscriptions": uris}}
    response = world.send(world.token("low"), rpc("subscriptions/listen", params))
    assert response.status == 200
    asked = [one for one in policy.seen if one.action == "subscriptions/listen"]
    assert len(asked[0].context["notifications"]["resourceSubscriptions"]) == 19
    actions = [one.action for one in policy.seen]
    assert sorted(actions) == sorted(["subscriptions/listen", *["use"] * 19])


def test_Refuses20SubscriptionsOfOneCallAndAsksNothing() -> None:
    policy = Recording()
    world = guarded(policy)
    before = len(policy.seen)
    params = {"notifications": {"resourceSubscriptions": ["file:///mapped"] * 20}}
    response = world.send(world.token("low"), rpc("subscriptions/listen", params))
    assert response.status == 400 and len(policy.seen) == before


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
def test_AuthorizesTheWholeNumber(id: Any, text: str) -> None:
    assert _asked(id) == text


@pytest.mark.parametrize("id", [1.5, 1e-7, 9_007_199_254_740_992, 1e21, 1e30])
def test_RefusesTheNumber(id: Any) -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        _asked(id)
