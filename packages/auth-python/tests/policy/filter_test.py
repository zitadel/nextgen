from __future__ import annotations

import json
from concurrent.futures import ThreadPoolExecutor
from typing import Any

import vectors
from mcp_server import ADMIN, Recording, Server, World, call, guarded, names, rpc

from zitadel_auth.policy.policy import coaz, create

_GATE = vectors.load("mcp_gate")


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


def test_ThePolicyFiltersLists() -> None:
    policy = Recording("tool/plain", "tool/both", "doc/mapped", "list/")
    world = guarded(policy)
    token = world.boss()
    tools = names(world.send(token, rpc("tools/list")))
    # The mapping of onlist reads an argument, so only a call can ask about it.
    assert {"open", "secret", "onlist"} <= set(tools) and not {"plain", "both"} & set(tools)
    assert "file:///mapped" not in names(world.send(token, rpc("resources/list")))
    templates = names(world.send(token, rpc("resources/templates/list")))
    assert "file:///items/{name}" in templates


class _ListsOnly:
    """Allows the list itself and then answers nothing about its entries."""

    def evaluate(self, questions: Any) -> Any:
        if questions[0].resource.type == "mcp_server":
            return Recording().evaluate(questions)
        raise RuntimeError("down")


def test_AListWithoutAPolicyAnswerFails() -> None:
    world = guarded(_ListsOnly())
    body = world.send(world.token("low"), rpc("tools/list")).body
    assert b'"tools"' not in body and b"error" in body


class _Stopping(Recording):
    def evaluate(self, questions: Any) -> Any:
        answers = Recording().evaluate(questions)
        for index, question in enumerate(questions):
            if question.resource.id in self.deny:
                no = type(answers[0])(False)
                return answers[:index] + [no] * (len(questions) - index)
        return answers


def test_ADenialDoesNotHideTheEntriesAfterIt() -> None:
    world = guarded(_Stopping("both", "open"))
    found = names(world.send(world.boss(), rpc("tools/list")))
    assert {"onlist", "plain", "secret"} <= set(found)
    assert not {"both", "open"} & set(found)


def _paged(more: int = 0) -> World:
    public = create(public=True)
    tools = {
        "a_open": public,
        "b_payroll": ADMIN,
        "c_open": public,
        "d_hidden": create(scopes=["todos:read"]),
        **{f"e{index:03}": public for index in range(more)},
    }
    return World(Server(tools, page=1))


def test_AFilteredListIsOnePageWithoutACursor() -> None:
    body = _paged().send("", rpc("tools/list")).body
    assert b"a_open" in body and b"c_open" in body
    assert not any(one in body for one in (b"nextCursor", b"payroll", b"hidden"))


def test_TheFirstRequestsAreFilteredToo() -> None:
    with ThreadPoolExecutor(16) as pool:
        for _ in range(20):
            world = _paged()
            for answer in pool.map(lambda _: world.send("", rpc("tools/list")), range(16)):
                assert b"payroll" not in answer.body and b"hidden" not in answer.body


def test_AtMost100PagesAreRead() -> None:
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


def test_SharedVisibilityVectors() -> None:
    entries = {k: _wrapped(v) for k, v in _GATE["visibility"]["entries"].items()}
    for case in _GATE["visibility"]["lists"]:
        world = _entries(entries, visible_to_everyone=case["visibleToEveryone"])
        _shared_lists(world, case["caller"], case["names"])
    for everyone in (False, True):
        world = _entries(entries, visible_to_everyone=everyone)
        for one in _GATE["visibility"]["calls"]:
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


def test_SharedMalformedVisibilityIsRefused() -> None:
    for rule in _GATE["visibility"]["malformed"]:
        world = World(Server({"malformed": _wrapped(rule)}))
        assert world.send(world.token(), call("malformed")).status == 500, rule


def test_SharedPolicyVisibilityVectors() -> None:
    entries = {}
    for name, entry in _GATE["policy"]["entries"].items():
        meta = dict(_wrapped(entry.get("rule")) or {})
        if entry.get("mapped"):
            meta.update(coaz("use", "entry", name))
        entries[name] = meta or None
    for case in _GATE["policy"]["anonymousLists"]:
        policy = Recording()
        world = _entries(entries, decider=policy, visible_to_everyone=case["visibleToEveryone"])
        _shared_lists(world, "", case["names"])
        for answer in _GATE["policy"]["anonymousCalls"]:
            assert world.send("", call(answer["name"])).status == answer["status"]
        assert not policy.seen
