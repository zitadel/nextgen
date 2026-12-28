import base64
import json
from typing import Any

import pytest
import vectors
from mcp_server import FakeMcpServer

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.policy.endpoint import ZitadelMcpEndpoint, ZitadelMcpEndpointOptions
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_MCP = vectors.load("mcp")
_GATE = vectors.load("mcp_gate")
_URL = "https://tools.example.com/mcp"


class Gate:
    def __init__(self, server: FakeMcpServer, callers: dict[str, Any], **options: Any) -> None:
        self.issuer = ZitadelFakeIssuer()
        self.callers = callers
        auth = ZitadelAuth(
            self.issuer.config(),
            ZitadelAuthOptions(transport=self.issuer, clock=self.issuer.clock),
        )
        options.setdefault("resource_url", _URL)
        options.setdefault("audiences", [self.issuer.client_id])
        self.endpoint = ZitadelMcpEndpoint(auth, server, ZitadelMcpEndpointOptions(**options))

    def token(self, name: str, extra: dict[str, Any] | None = None) -> str:
        caller = self.callers[name]
        team = caller["team"]
        return self.issuer.token(
            {
                "sub": name,
                "scope": " ".join(caller["scopes"]),
                "amr": ["pwd", "mfa"] if caller.get("mfa") else ["pwd"],
                "auth_time": int(self.issuer.clock.now()),
                "urn:zitadel:iam:user:resourceowner:id": team,
                "urn:zitadel:iam:org:project:roles": {r: {team: "x"} for r in caller["roles"]},
                **(extra or {}),
            }
        )

    def send(
        self,
        caller: str | None,
        body: bytes,
        extra: dict[str, str] | None = None,
        claims: dict[str, Any] | None = None,
        method: str = "POST",
    ) -> Response:
        headers = Headers(
            {"content-type": "application/json", "accept": "application/json, text/event-stream"}
        )
        if caller is not None:
            headers.set("authorization", f"Bearer {self.token(caller, claims)}")
        for name, value in (extra or {}).items():
            headers.set(name, value)
        return self.endpoint.fetch(Request(_URL, method, headers, body))

    def call(
        self,
        caller: str | None,
        method: str,
        params: dict[str, Any] | None = None,
        extra: dict[str, str] | None = None,
    ) -> Response:
        body = {"jsonrpc": "2.0", "id": 1, "method": method, "params": params or {}}
        return self.send(caller, json.dumps(body).encode(), extra)


def _meta(rule: Any) -> Any:
    return None if rule is None else {"com.zitadel/access": rule}


def _mcp_gate() -> Gate:
    tools = {name: _meta(rule) for name, rule in _MCP["rules"].items()}
    for index, rule in enumerate(_MCP["malformedRules"]):
        tools[f"malformed{index}"] = {"com.zitadel/access": rule}
    server = FakeMcpServer(
        tools,
        {uri: _meta(rule) for uri, rule in _MCP["resources"].items()},
        {uri: _meta(rule or None) for uri, rule in _MCP["resourceTemplates"].items()},
        {name: _meta(rule) for name, rule in _MCP["prompts"].items()},
    )
    return Gate(server, _MCP["callers"], audiences=[_URL])


@pytest.mark.parametrize("case", _MCP["cases"], ids=lambda c: c["name"])
def test_MCPVectors(case: dict) -> None:
    if "requestBase64" in case:
        body = base64.b64decode(case["requestBase64"])
    else:
        body = (case.get("request") or json.dumps(case.get("body"))).encode()
    gate = _mcp_gate()
    response = gate.send(case["caller"], body, claims={"aud": [_URL]} if case["caller"] else None)
    assert response.status == case["status"], response.body
    answer = response.body.decode() + str(response.headers.get("www-authenticate"))
    assert case.get("contains", "") in answer


@pytest.mark.parametrize("index", range(len(_MCP["malformedRules"])))
def test_MalformedRulesAnswer500(index: int) -> None:
    response = _mcp_gate()
    body = {
        "jsonrpc": "2.0",
        "id": 1,
        "method": "tools/call",
        "params": {"name": f"malformed{index}", "arguments": {}},
    }
    answer = response.send("boss", json.dumps(body).encode(), claims={"aud": [_URL]})
    assert answer.status == 500


_ENTRIES = {name: _meta(rule) for name, rule in _GATE["visibility"]["entries"].items()}


def _shared(tools: dict[str, Any] | None = None, **options: Any) -> Gate:
    server = FakeMcpServer(_ENTRIES if tools is None else tools)
    return Gate(server, _GATE["callers"], **options)


def _names(response: Response) -> list[str]:
    return sorted(t["name"] for t in json.loads(response.body)["result"]["tools"])


@pytest.mark.parametrize("case", _GATE["visibility"]["lists"])
def test_SharedVisibilityVectors(case: dict) -> None:
    gate = _shared(visible_to_everyone=case["visibleToEveryone"])
    assert _names(gate.call(case["caller"], "tools/list")) == case["names"]


@pytest.mark.parametrize("case", _GATE["visibility"]["calls"])
def test_SharedVisibilityCalls(case: dict) -> None:
    gate = _shared(visible_to_everyone=True)
    answer = gate.call(case["caller"], "tools/call", {"name": case["name"]})
    assert answer.status == case["status"]


@pytest.mark.parametrize("rule", _GATE["visibility"]["malformed"])
def test_SharedMalformedVisibilityIsRefused(rule: Any) -> None:
    gate = _shared({"broken": {"com.zitadel/access": rule}})
    assert gate.call("ada", "tools/call", {"name": "broken"}).status == 500


@pytest.mark.parametrize("case", _GATE["policy"]["anonymousLists"])
def test_SharedPolicyVisibilityVectors(case: dict) -> None:
    class Allow:
        def evaluate(self, questions: Any) -> Any:
            raise AssertionError("a caller without a token asks no decision")

    tools = {}
    for name, entry in _GATE["policy"]["entries"].items():
        meta = {}
        if entry.get("rule") is not None:
            meta["com.zitadel/access"] = entry["rule"]
        if entry.get("mapped"):
            meta["net.openid.authzen/coaz-mcp"] = {
                "evaluation": {
                    "subject": {"type": "identity", "id": "$token.sub"},
                    "action": {"name": "use"},
                    "resource": {"type": "entry", "id": name},
                }
            }
        tools[name] = meta
    gate = _shared(tools, decider=Allow(), visible_to_everyone=case["visibleToEveryone"])
    assert _names(gate.call(None, "tools/list")) == sorted(case["names"])
    for one in _GATE["policy"]["anonymousCalls"]:
        answer = gate.call(None, "tools/call", {"name": one["name"]})
        assert (one["name"], answer.status) == (one["name"], one["status"])


@pytest.mark.parametrize("case", _GATE["sessions"], ids=lambda c: c["name"])
def test_SharedSessionVectors(case: dict) -> None:
    gate = Gate(FakeMcpServer(_ENTRIES, session="s1"), _GATE["callers"])
    gate.call(case["opener"], "tools/list")
    statuses = [
        gate.call(
            one["caller"],
            one["method"],
            {"name": "plain"} if one["method"] == "tools/call" else {},
            {"mcp-session-id": "s1"},
        ).status
        for one in case["requests"]
    ]
    assert statuses == [one["status"] for one in case["requests"]]


@pytest.mark.parametrize("case", _GATE["streams"])
def test_SharedStreamVectors(case: dict) -> None:
    gate = Gate(FakeMcpServer(_ENTRIES, session="s1"), _GATE["callers"])
    gate.call(case["opener"], "tools/list")
    answer = gate.send(case["caller"], b"", {"mcp-session-id": "s1"}, method=case["method"])
    assert answer.status == case["status"]


@pytest.mark.parametrize("case", _GATE["uris"]["cases"])
def test_SharedURIVectors(case: dict) -> None:
    server = FakeMcpServer(
        resources={u: _meta(r) for u, r in _GATE["uris"]["resources"].items()},
        templates={u: None for u in _GATE["uris"]["templates"]},
    )
    gate = Gate(server, _GATE["callers"])
    answer = gate.call(case["caller"], "resources/read", {"uri": case["uri"]})
    assert answer.status == case["status"], case["uri"]


@pytest.mark.parametrize("case", _GATE["addresses"])
def test_SharedAddressVectors(case: dict) -> None:
    gate = _shared(resource_url=case["resource"], origins=case["allowed"])
    headers = Headers(
        {
            "host": case["host"],
            "origin": case["origin"],
            "access-control-request-method": "POST",
        }
    )
    answer = gate.endpoint.fetch(Request(case["resource"], "OPTIONS", headers))
    assert answer.status == case["status"]


def test_SharedNoAnonymousListingVectors() -> None:
    case = _GATE["noAnonymousListing"]
    assert _shared(anonymous_listing=False).call(None, case["method"]).status == case["status"]
