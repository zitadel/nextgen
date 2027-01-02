from __future__ import annotations

import json
from concurrent.futures import ThreadPoolExecutor
from typing import Any

import pytest
from mcp_server import ADMIN, Server, World, call, guarded, names, rpc

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.permission.permission import ZitadelAnswer, ZitadelQuestion
from zitadel_auth.policy.policy import create

_GATE = {
    "callers": {
        "ada": {"team": "acme", "roles": [], "scopes": []},
        "boss": {"team": "acme", "roles": ["admin"], "scopes": ["todos:delete"]},
    },
    "visibility": {
        "entries": {
            "open": {"public": True},
            "plain": None,
            "admin": {"roles": ["admin"]},
            "admin_shown": {"roles": ["admin"], "visibleToEveryone": True},
            "admin_hidden": {"roles": ["admin"], "visibleToEveryone": False},
            "team_shown": {"team": {"required": True}, "visibleToEveryone": True},
            "scoped": {"scopes": ["todos:delete"]},
            "plain_shown": {"visibleToEveryone": True},
        },
        "lists": [
            {
                "visibleToEveryone": False,
                "caller": None,
                "names": ["admin_shown", "open", "plain", "plain_shown", "team_shown"],
            },
            {
                "visibleToEveryone": False,
                "caller": "ada",
                "names": ["admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"],
            },
            {
                "visibleToEveryone": False,
                "caller": "boss",
                "names": [
                    "admin",
                    "admin_hidden",
                    "admin_shown",
                    "open",
                    "plain",
                    "plain_shown",
                    "scoped",
                    "team_shown",
                ],
            },
            {
                "visibleToEveryone": True,
                "caller": None,
                "names": [
                    "admin",
                    "admin_shown",
                    "open",
                    "plain",
                    "plain_shown",
                    "scoped",
                    "team_shown",
                ],
            },
            {
                "visibleToEveryone": True,
                "caller": "ada",
                "names": [
                    "admin",
                    "admin_shown",
                    "open",
                    "plain",
                    "plain_shown",
                    "scoped",
                    "team_shown",
                ],
            },
            {
                "visibleToEveryone": True,
                "caller": "boss",
                "names": [
                    "admin",
                    "admin_hidden",
                    "admin_shown",
                    "open",
                    "plain",
                    "plain_shown",
                    "scoped",
                    "team_shown",
                ],
            },
        ],
        "calls": [
            {"caller": None, "tool": "admin_shown", "status": 401},
            {"caller": None, "tool": "plain_shown", "status": 401},
            {"caller": "ada", "tool": "admin_shown", "status": 403},
            {"caller": "ada", "tool": "admin", "status": 403},
            {"caller": "ada", "tool": "plain_shown", "status": 200},
            {"caller": "boss", "tool": "admin_shown", "status": 200},
        ],
        "malformed": [
            {"visibleToEveryone": "yes"},
            {"visibleToEveryone": None},
            {"public": True, "visibleToEveryone": True},
        ],
    },
    "policy": {
        "entries": {
            "open": {"rule": {"public": True}},
            "plain": {},
            "admin": {"rule": {"roles": ["admin"]}},
            "admin_shown": {"rule": {"roles": ["admin"], "visibleToEveryone": True}},
            "plain_hidden": {"rule": {"visibleToEveryone": False}},
        },
        "anonymousLists": [
            {"visibleToEveryone": False, "names": ["admin_shown", "open", "plain"]},
            {
                "visibleToEveryone": True,
                "names": ["admin", "admin_shown", "open", "plain"],
            },
        ],
        "anonymousCalls": [
            {"name": "plain", "status": 401},
            {"name": "open", "status": 200},
        ],
    },
    "sessions": [
        {
            "name": "the first token claims a session without one",
            "opener": None,
            "requests": [
                {"caller": None, "method": "tools/list", "status": 200},
                {"caller": "ada", "method": "tools/call", "status": 200},
                {"caller": "ada", "method": "tools/list", "status": 200},
                {"caller": "boss", "method": "tools/list", "status": 404},
                {"caller": None, "method": "tools/list", "status": 404},
                {"caller": None, "method": "tools/call", "status": 401},
                {"caller": "ada", "method": "tools/call", "status": 200},
            ],
        },
        {
            "name": "a session opened with a token",
            "opener": "ada",
            "requests": [
                {"caller": "boss", "method": "tools/list", "status": 404},
                {"caller": None, "method": "tools/list", "status": 404},
                {"caller": None, "method": "tools/call", "status": 401},
                {"caller": "ada", "method": "tools/list", "status": 200},
            ],
        },
    ],
    "streams": [
        {"opener": None, "caller": None, "method": "GET", "status": 200},
        {"opener": None, "caller": None, "method": "DELETE", "status": 204},
        {"opener": "ada", "caller": None, "method": "GET", "status": 404},
        {"opener": "ada", "caller": None, "method": "DELETE", "status": 404},
        {"opener": "ada", "caller": "boss", "method": "DELETE", "status": 404},
    ],
    "uris": {
        "resources": {
            "https://tools.example/secret": {"roles": ["admin"]},
            "note://vault/secret": {"roles": ["admin"]},
            "file:///docs/admin": {"roles": ["admin"]},
            "http://tools.example/plain": {"roles": ["admin"]},
            "https://[::1]/secret": {"roles": ["admin"]},
            "doc://list": None,
        },
        "templates": [
            "doc://{+path}",
            "https://{+rest}",
            "http://{+rest}",
            "note://{+rest}",
            "file://{+rest}",
        ],
        "cases": [
            {"caller": "ada", "uri": "doc://a%20b", "status": 200},
            {"caller": "ada", "uri": "doc://a%3Ab", "status": 200},
            {"caller": "ada", "uri": "doc://list", "status": 200},
            {"caller": "ada", "uri": "doc://list?page=2", "status": 403},
            {"caller": "ada", "uri": "https://tools.example/other", "status": 200},
            {"caller": "boss", "uri": "https://tools.example/secret", "status": 200},
            {"caller": "ada", "uri": "https://tools.example/secret", "status": 403},
            {"caller": "ada", "uri": "https://tools.example./secret", "status": 403},
            {"caller": "ada", "uri": "https://u@tools.example/secret", "status": 403},
            {"caller": "ada", "uri": "https://tools.example:443/secret", "status": 403},
            {"caller": "ada", "uri": "https://u@tools.example.:443/secret", "status": 403},
            {"caller": "ada", "uri": "https://tools.example:/secret", "status": 403},
            {"caller": "ada", "uri": "https://tools.example:0443/secret", "status": 403},
            {"caller": "ada", "uri": "file://u@/docs/admin", "status": 403},
            {"caller": "ada", "uri": "https://u:pw@tools.example/secret/", "status": 403},
            {"caller": "ada", "uri": "http://tools.example:80/plain", "status": 403},
            {"caller": "ada", "uri": "https://[::1]:443/secret", "status": 403},
            {"caller": "ada", "uri": "https://tools.example:8443/secret", "status": 200},
            {"caller": "ada", "uri": "https://tools.example.org/secret", "status": 200},
            {"caller": "ada", "uri": "note://vault./secret", "status": 403},
            {"caller": "ada", "uri": "note://u@vault/secret", "status": 403},
            {"caller": "ada", "uri": "note://vault/other", "status": 200},
        ],
    },
    "noAnonymousListing": {"method": "tools/list", "status": 401},
    "addresses": [
        {
            "resource": "https://tools.example.com:443/mcp",
            "allowed": [],
            "host": "tools.example.com",
            "origin": "https://tools.example.com",
            "status": 204,
        },
        {
            "resource": "https://tools.example.com/mcp",
            "allowed": [],
            "host": "tools.example.com:443",
            "origin": "https://tools.example.com:443",
            "status": 204,
        },
        {
            "resource": "http://localhost:80/mcp",
            "allowed": [],
            "host": "localhost",
            "origin": "http://localhost",
            "status": 204,
        },
        {
            "resource": "https://tools.example.com/mcp",
            "allowed": ["https://app.example.com:443"],
            "host": "tools.example.com",
            "origin": "https://app.example.com",
            "status": 204,
        },
        {
            "resource": "https://tools.example.com/mcp",
            "allowed": ["http://app.example.com"],
            "host": "tools.example.com",
            "origin": "http://app.example.com:80",
            "status": 204,
        },
        {
            "resource": "https://tools.example.com/mcp",
            "allowed": ["https://app.example.com:8443"],
            "host": "tools.example.com",
            "origin": "https://app.example.com",
            "status": 403,
        },
        {
            "resource": "https://tools.example.com:443/mcp",
            "allowed": [],
            "host": "other.example.com",
            "origin": "https://tools.example.com",
            "status": 421,
        },
    ],
}


def test_ListsShowWhatTheCallerCanCall() -> None:
    for stateful in (False, True):
        world = guarded(stateful=stateful)
        for token, shows, hides in (
            ("", {"open"}, {"secret"}),
            (world.token("low"), {"open", "plain"}, {"secret"}),
            (world.boss(), {"secret"}, set()),
        ):
            found = set(names(world.send(token, rpc("tools/list"))))
            assert shows <= found and not hides & found, (token, found)


def _paged(more: int = 0, stateful: bool = False) -> World:
    public = create(public=True)
    tools = {
        "a_open": public,
        "b_payroll": ADMIN,
        "c_open": public,
        "d_hidden": create(scopes=["todos:read"]),
        **{f"e{index:03}": public for index in range(more)},
    }
    return World(Server(tools, page=1, stateful=stateful))


def test_ReturnsEveryPageOfAListAsOneWithoutACursor() -> None:
    body = _paged().send("", rpc("tools/list")).body
    assert b"a_open" in body and b"c_open" in body
    assert not any(one in body for one in (b"nextCursor", b"payroll", b"hidden"))


def test_FiltersListsThatAreAskedForAtOnceOnAFreshStatefulGate() -> None:
    with ThreadPoolExecutor(16) as pool:
        for _ in range(20):
            world = _paged(stateful=True)
            for answer in pool.map(lambda _: world.send("", rpc("tools/list")), range(16)):
                assert b"payroll" not in answer.body and b"hidden" not in answer.body


def test_HasNoRulesWhenTheServerHasMorePagesThanTheGateReads() -> None:
    # 100 pages are the most that the rules are read from, and that follow the first of a list.
    for count, listed, called in ((96, True, True), (97, True, False), (98, False, False)):
        world = _paged(count)
        assert (b'"a_open"' in world.send("", rpc("tools/list")).body) is listed, count
        assert (world.send("", call("a_open")).status == 200) is called, count


def _entries(rules: dict[str, Any], **options: Any) -> World:
    metas = rules
    server = Server(
        metas,
        {f"item://{name}": meta for name, meta in metas.items()},
        {f"item://{name}/{{id}}": meta for name, meta in metas.items()},
        metas,
    )
    return World(server, **options)


def _listed(response: Any) -> list[str]:
    result = json.loads(response.body)["result"]
    return sorted(
        e["name"].removeprefix("item://").removesuffix("/{id}") for e in next(iter(result.values()))
    )


def _wrapped(rule: Any) -> Any:
    return None if rule is None else {"com.zitadel/access": rule}


@pytest.mark.parametrize(
    "case",
    _GATE["visibility"]["lists"],
    ids=lambda case: f"{case['visibleToEveryone']}-{case['caller']}",
)
def test_ListsWithTheGateVisibleToEveryoneToCaller(case: dict) -> None:
    entries = {k: _wrapped(v) for k, v in _GATE["visibility"]["entries"].items()}
    world = _entries(entries, visible_to_everyone=case["visibleToEveryone"])
    _shared_lists(world, case["caller"], case["names"])


@pytest.mark.parametrize(
    "one",
    _GATE["visibility"]["calls"],
    ids=lambda one: f"{one['caller']}-{one['tool']}",
)
def test_AnswersACallOfToolByCallerWithStatus(one: dict) -> None:
    entries = {k: _wrapped(v) for k, v in _GATE["visibility"]["entries"].items()}
    for everyone in (False, True):
        world = _entries(entries, visible_to_everyone=everyone)
        caller = one["caller"]
        found = _GATE["callers"].get(caller)
        token = (
            world.token(
                caller,
                team=found["team"],
                roles=tuple(found["roles"]),
                scope=" ".join(found["scopes"]),
            )
            if found
            else ""
        )
        assert world.send(token, call(one["tool"])).status == one["status"], (everyone, one)


def _shared_lists(world: World, caller: str, want: list[str]) -> None:
    token = ""
    if caller:
        one = _GATE["callers"][caller]
        token = world.token(
            caller,
            team=one["team"],
            roles=tuple(one["roles"]),
            scope=" ".join(one["scopes"]),
        )
    for method in ("tools/list", "prompts/list", "resources/list", "resources/templates/list"):
        assert _listed(world.send(token, rpc(method))) == sorted(want), (method, caller)


def test_AnswersTheBrokenRuleWith500() -> None:
    for rule in _GATE["visibility"]["malformed"]:
        world = World(Server({"malformed": _wrapped(rule)}))
        assert world.send(world.token(), call("malformed")).status == 500, rule


def test_ListsWithTheGateVisibleToEveryoneToACallerWithoutAToken() -> None:
    entries = {k: _wrapped(v.get("rule")) for k, v in _GATE["policy"]["entries"].items()}
    for case in _GATE["policy"]["anonymousLists"]:
        world = _entries(entries, visible_to_everyone=case["visibleToEveryone"])
        _shared_lists(world, "", case["names"])
        for answer in _GATE["policy"]["anonymousCalls"]:
            assert world.send("", call(answer["name"])).status == answer["status"]


def test_LeavesAnEntryWithABrokenRuleOutOfItsList() -> None:
    world = World(
        Server({"plain": None, "open": create(public=True), "broken": {"com.zitadel/access": None}})
    )
    assert names(world.send(world.token("low"), rpc("tools/list"))) == ["open", "plain"]


def _resource_meta(everyone: bool | None) -> dict[str, Any]:
    return create(roles=["admin"], visible_to_everyone=everyone)


@pytest.mark.parametrize(
    ("gate", "own", "template", "expected"),
    [
        (False, True, True, ["note://one"]),
        (False, True, False, []),
        (False, True, None, []),
        (False, None, True, []),
        (False, None, None, []),
        (True, None, False, []),
        (True, False, None, []),
        (True, None, None, ["note://one"]),
    ],
)
def test_ListsAResourceWithTheGateItsRuleAndItsTemplate(
    gate: bool, own: bool | None, template: bool | None, expected: list[str]
) -> None:
    server = Server(
        resources={"note://one": _resource_meta(own)},
        templates={"note://{id}": _resource_meta(template)},
    )
    world = World(server, visible_to_everyone=gate)
    assert names(world.send("", rpc("resources/list"))) == expected


@pytest.mark.parametrize(
    ("method", "params"),
    [
        ("tools/call", {"name": "shown"}),
        ("prompts/get", {"name": "shown"}),
        ("resources/read", {"uri": "note://shown"}),
    ],
)
def test_NeverLetsRunBecauseTheEntryIsVisible(method: str, params: dict[str, Any]) -> None:
    server = Server({"shown": ADMIN}, {"note://shown": ADMIN}, prompts={"shown": ADMIN})
    world = World(server, visible_to_everyone=True)
    assert world.send("", rpc(method, params)).status == 401
    assert world.send(world.token(), rpc(method, params)).status == 403


def test_PassesANotificationOnAStreamThatStaysOpen() -> None:
    world = guarded(stateful=True)
    token = world.token()
    session = world.send(token, rpc("tools/list")).headers.get("mcp-session-id")
    stream = world.send(token, b"", {"mcp-session-id": str(session)}, method="GET")
    assert stream.stream is not None
    world.server.streams[-1].put(
        b'event: message\ndata: {"jsonrpc":"2.0","method":"notifications/tools/list_changed"}\n\n'
    )
    assert b"list_changed" in next(iter(stream.stream))


def _answer(kind: str, message: dict[str, Any]) -> bytes:
    text = json.dumps(message)
    return f"data: {text}\n\n".encode() if kind == "text/event-stream" else text.encode()


@pytest.mark.parametrize("kind", ["application/json", "text/event-stream"])
def test_FiltersAListThatAnswersAnotherMethod(kind: str) -> None:
    message = {
        "jsonrpc": "2.0",
        "id": 1,
        "result": {
            "tools": [{"name": "plain"}, {"name": "secret", "_meta": ADMIN}],
            "nextCursor": "secret",
        },
    }
    server = Server({"plain": None, "secret": ADMIN}, canned={1: (kind, _answer(kind, message))})
    world = World(server)
    text = world.send(world.token("low"), rpc("ping")).body.decode()
    assert "plain" in text and "secret" not in text


@pytest.mark.parametrize(
    ("kind", "text"),
    [
        ("application/json", "secret"),
        ("application/json", '{"jsonrpc":"2.0","id":77,"result":{"x":"secret"}}'),
        ("application/json", '{"jsonrpc":"2.0","id":77,"result":{"tools":"secret"}}'),
        ("text/plain", "secret"),
    ],
)
def test_NeverPassesAsAList(kind: str, text: str) -> None:
    world = World(Server({"plain": None}, canned={77: (kind, text.encode())}))
    answer = world.send(world.token("low"), {**rpc("tools/list"), "id": 77})
    body = answer.body.decode()
    assert "secret" not in body and "-32603" in body


def test_ReadsAllPagesOfAListThatAnswersAnotherMethod() -> None:
    message = {
        "jsonrpc": "2.0",
        "id": 1,
        "result": {"tools": [{"name": "t0"}], "nextCursor": "1"},
    }
    canned = {1: ("application/json", json.dumps(message).encode())}
    world = World(Server({"t0": None, "t1": None}, page=1, canned=canned))
    assert names(world.send(world.token("low"), rpc("ping"))) == ["t0", "t1"]


def test_DoesNotPassTheCursorOfAClientToTheServer() -> None:
    listed = names(_paged().send("", rpc("tools/list", {"cursor": "1"})))
    assert {"a_open", "c_open"} <= set(listed)


def test_ListsNothingWithoutATokenWhenAnonymousListingIsOff() -> None:
    world = guarded(anonymous_listing=False, visible_to_everyone=True)
    assert world.send("", rpc("tools/list")).status == 401


def test_ListsToOnlyTheToolsThatItCanCall() -> None:
    world = World(
        Server(
            {
                "plain": None,
                "pub": create(public=True),
                "admin": ADMIN,
                "scoped": create(scopes=["todos:delete"]),
                "owner_team": create(team={"required": True}),
            }
        )
    )
    assert names(world.send("", rpc("tools/list"))) == ["plain", "pub"]
    assert names(world.send(world.token("low"), rpc("tools/list"))) == ["plain", "pub", "scoped"]
    assert names(world.send(world.boss(), rpc("tools/list"))) == [
        "admin",
        "owner_team",
        "plain",
        "pub",
        "scoped",
    ]


def _visibility_world(visible_to_everyone: bool | None = None) -> World:
    entries = {"shown": True, "hidden": False, "unset": None}
    tools, prompts, resources, templates = {}, {}, {}, {}
    for name, everyone in entries.items():
        rule = create(roles=["admin"], visible_to_everyone=everyone)
        tools[name] = rule
        prompts[name] = rule
        resources[f"note://{name}"] = rule
        templates[f"{name}://{{id}}"] = rule
    return World(
        Server(tools, resources, templates, prompts=prompts),
        visible_to_everyone=visible_to_everyone,
    )


@pytest.mark.parametrize(
    ("method", "shown"),
    [
        ("tools/list", "shown"),
        ("prompts/list", "shown"),
        ("resources/list", "note://shown"),
        ("resources/templates/list", "shown://{id}"),
    ],
)
def test_LetsOneEntryOfBeVisibleToEveryone(method: str, shown: str) -> None:
    world = _visibility_world()
    assert names(world.send("", rpc(method))) == [shown]
    assert names(world.send(world.token("low"), rpc(method))) == [shown]


@pytest.mark.parametrize(
    ("method", "hidden"),
    [
        ("tools/list", "hidden"),
        ("prompts/list", "hidden"),
        ("resources/list", "note://hidden"),
        ("resources/templates/list", "hidden://{id}"),
    ],
)
def test_LetsOneEntryOfStayHiddenFromTheRest(method: str, hidden: str) -> None:
    listed = names(_visibility_world(visible_to_everyone=True).send("", rpc(method)))
    assert len(listed) == 2
    assert hidden not in listed


@pytest.mark.parametrize(
    ("method", "plain", "admin"),
    [
        ("prompts/list", [], ["ask"]),
        ("resources/list", [], ["note://hidden"]),
        ("resources/templates/list", ["doc://{+path}"], ["doc://{+path}", "note://{id}"]),
    ],
)
def test_Filters(method: str, plain: list[str], admin: list[str]) -> None:
    world = World(
        Server(
            prompts={"ask": ADMIN},
            resources={"note://hidden": ADMIN},
            templates={"doc://{+path}": None, "note://{id}": ADMIN},
        )
    )
    assert names(world.send(world.token("low"), rpc(method))) == plain
    assert names(world.send(world.boss(), rpc(method))) == admin


class Decides:
    """A custom decider that answers roles with one outcome, or fails."""

    answers = ("role",)

    def __init__(self, outcome: bool | Exception) -> None:
        self.outcome = outcome

    def decide(self, questions: list[ZitadelQuestion]) -> list[ZitadelAnswer]:
        if isinstance(self.outcome, Exception):
            raise self.outcome
        return [ZitadelAnswer(allowed=self.outcome is True) for _ in questions]


def _listing(outcome: bool | Exception) -> World:
    server = Server({"admin": ADMIN, "plain": None})
    return World(server, wiring={"decider": Decides(outcome)})


def test_LeavesOutAToolWithARoleThatTheDeciderRefuses() -> None:
    world = _listing(False)
    listed = names(world.send(world.boss(), rpc("tools/list")))
    assert listed == ["plain"]


def test_LeavesOutAToolWithARoleWhenTheDeciderFailsAndTheFailureIsNotTemporary() -> None:
    world = _listing(RuntimeError("boom"))
    assert names(world.send(world.boss(), rpc("tools/list"))) == ["plain"]


def test_AnswersAListThatATemporaryFailureOfTheDeciderCannotBeReadFor() -> None:
    world = _listing(ZitadelAuthError("server_unavailable"))
    body = json.loads(world.send(world.boss(), rpc("tools/list")).body)
    assert body["error"]["code"] == -32603
