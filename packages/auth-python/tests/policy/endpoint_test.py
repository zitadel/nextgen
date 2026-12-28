import asyncio
import base64
import json
from collections.abc import Iterator
from contextlib import contextmanager
from typing import Any

import pytest
import vectors
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ec
from mcp import ClientSession
from mcp.client.streamable_http import streamable_http_client
from mcp.server.mcpserver import MCPServer
from mcp.shared.uri_template import UriTemplate
from mcp_server import (
    ADMIN,
    URL,
    FakeMcpServer,
    Recording,
    Server,
    World,
    call,
    challenge,
    guarded,
    rpc,
)

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.integrations.mcp import ZitadelMcpAsgiHandler, mcp_http_client
from zitadel_auth.jose.jose import ZitadelPemSigner
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.policy.endpoint import ZitadelMcpEndpoint, ZitadelMcpEndpointOptions, _template
from zitadel_auth.policy.policy import coaz, create
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.web import Headers, Request, Response, Stream
from zitadel_auth.proof.dpop import ZitadelDPoPChecker, ZitadelDPoPSender
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.telemetry.telemetry import subscribe_operations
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
    for index in range(len(_MCP["malformedRules"])):
        _malformed(index)


def _malformed(index: int) -> None:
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
    for stream in _GATE["streams"]:
        _stream(stream)


def _stream(case: dict) -> None:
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


def test_ACallerWithoutATokenReadsAndEndsItsSession() -> None:
    world = guarded(stateful=True)
    session = _open(world, "")
    assert world.send("", None, session, "GET").status == 200
    assert world.send("", None, session, "DELETE").status == 204


def _open(world: World, token: str) -> dict[str, str]:
    answer = world.send(token, rpc("initialize"))
    return {"mcp-session-id": answer.headers["mcp-session-id"]}


def test_AClaimedSessionClosesItsAnonymousStream() -> None:
    world = guarded(stateful=True)
    session = _open(world, "")
    anonymous = world.send("", None, session, "GET")
    assert anonymous.status == 200 and anonymous.stream is not None
    ended: list[bool] = []
    anonymous.stream.on_close(lambda: ended.append(True))
    assert world.send(world.token("ada"), call("plain"), session).status == 200
    assert ended
    assert world.send(world.token("ada"), None, session, "GET").status == 200


def test_AClientThatLogsInAfterConnectingKeepsItsSession() -> None:
    world = guarded(stateful=True)
    session = _open(world, "")
    assert world.send("", rpc("tools/list"), session).status == 200
    for _ in range(2):
        assert world.send(world.token("ada"), call("plain"), session).status == 200


def test_ASessionBelongsToOneCaller() -> None:
    world = guarded(stateful=True)
    alice, bob = world.token("alice"), world.token("bob")
    cancel = {"jsonrpc": "2.0", "method": "notifications/cancelled", "params": {"requestId": 1}}
    for opener in ("", alice):
        session = _open(world, opener)
        steps: list[tuple[str, str, Any, int]] = [
            ("POST", alice, call("plain"), 200),
            ("POST", bob, call("plain"), 404),
            ("GET", bob, None, 404),
            ("DELETE", bob, None, 404),
            ("POST", "", rpc("tools/list"), 404),
            ("POST", "", cancel, 404),
            ("POST", "", call("plain"), 401),
            ("POST", alice, call("plain"), 200),
        ]
        if not opener:
            steps.insert(0, ("POST", "", rpc("tools/list"), 200))
        for index, (method, token, body, status) in enumerate(steps):
            assert world.send(token, body, session, method).status == status, (opener, index)


def test_SessionsWithoutATokenAreBounded() -> None:
    world = guarded(stateful=True)
    first, second = _open(world, ""), _open(world, "")

    def listed(session: dict[str, str]) -> int:
        world.issuer.clock.advance(0.001)
        return world.send("", rpc("tools/list"), session).status

    # The second one is now the one that was used longest ago.
    assert listed(first) == 200
    for _ in range(999):
        world.issuer.clock.advance(0.001)
        _open(world, "")
    assert listed(second) == 404 and listed(first) == 200
    assert second["mcp-session-id"] in world.server.deleted


def test_ASessionKeepsTheRulesOfItsServer() -> None:
    class PerCaller(Server):
        def fetch(self, request: Request, auth_info: Any = None, parsed_body: Any = None) -> Any:
            self.tools = {"do": create(public=True) if "x-open" in request.headers else ADMIN}
            return super().fetch(request, auth_info, parsed_body)

    world = World(PerCaller(stateful=True))
    token = world.token()
    session = _open(world, token)
    opened = {**session, "x-open": "1"}
    assert world.send(token, call("do"), opened).status == 403
    unknown = {"mcp-session-id": "unknown", "x-open": "1"}
    assert world.send(world.boss(), call("do"), unknown).status == 404


def test_ARoleRuleNeedsAnActiveTeam() -> None:
    world = guarded()
    token = world.token("low", **{"urn:zitadel:iam:org:project:roles": {"admin": {"x": "x"}}})
    assert world.send(token, call("secret")).status == 403


def test_AGateWithoutBearerTokens() -> None:
    checker = _checker()
    rules = {"plain": None, "open": create(public=True)}
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        World(Server(rules), proofs=(checker,))
    world = World(Server(rules), proofs=(checker,), anonymous_listing=False)
    sender, bound = _bound(world)
    for token, name, scheme, status, says in (
        (bound, "plain", "DPoP", 200, ""),
        (bound, "open", "DPoP", 500, ""),
        (world.token("bob"), "plain", "Bearer", 401, 'DPoP error="invalid_token"'),
        ("", "open", "", 401, "DPoP resource_metadata="),
    ):
        answer = _dpop(world, sender, scheme, token, name)
        assert answer.status == status, (name, scheme, challenge(answer))
        assert says in challenge(answer) and "Bearer " not in challenge(answer)
    document = world.endpoint.metadata().body
    assert b'"dpop_bound_access_tokens_required":true' in document


def _checker(**options: Any) -> ZitadelDPoPChecker:
    return ZitadelDPoPChecker(ZitadelReplayGuard(ZitadelMemoryCache()), **options)


def _bound(world: World) -> tuple[ZitadelDPoPSender, str]:
    key = ec.generate_private_key(ec.SECP256R1())
    pem = key.private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    ).decode()
    sender = ZitadelDPoPSender(ZitadelPemSigner(pem, algorithm="ES256"))
    return sender, world.token("ada", cnf={"jkt": str(sender.thumbprint())})


def _dpop(world: World, sender: ZitadelDPoPSender, scheme: str, token: str, name: str) -> Response:
    headers: dict[str, str] = {}
    if scheme == "DPoP":
        proven = sender.prove(Request(URL, "POST"), ZitadelAccessToken(token))
        headers["dpop"] = proven.headers["dpop"]
        headers["authorization"] = f"DPoP {token}"
    elif scheme:
        headers["authorization"] = f"{scheme} {token}"
    return world.send("", call(name), headers)


_DPOP_RULES = {
    "pay": create(proof="dpop", scopes=["pay"]),
    "proof": create(proof="dpop"),
    "plain": None,
    "open": create(public=True),
}


def test_AToolThatNeedsDPoP() -> None:
    world = World(Server(_DPOP_RULES), proofs=(_checker(allow_bearer=True),))
    sender, bound = _bound(world)
    bearer = world.token("bob")
    for scheme, token, name, status, says, never in (
        ("DPoP", bound, "proof", 200, "", ""),
        ("DPoP", bound, "plain", 200, "", ""),
        ("Bearer", bearer, "plain", 200, "", ""),
        ("", "", "open", 200, "", ""),
        ("Bearer", bearer, "proof", 401, 'DPoP error="invalid_token"', "Bearer"),
        ("", "", "proof", 401, "resource_metadata=", "Bearer"),
        ("Bearer", bound, "open", 401, 'Bearer error="invalid_token"', ""),
        ("DPoP", bound, "pay", 403, 'DPoP error="insufficient_scope", scope="pay"', "Bearer"),
        ("", "", "plain", 401, "resource_metadata=", ""),
    ):
        answer = _dpop(world, sender, scheme, token, name)
        found = challenge(answer)
        assert answer.status == status and says in found, (scheme, name, answer.status, found)
        assert not never or never not in found, (scheme, name, found)


def test_ADPoPRuleNeedsAChecker() -> None:
    world = World(Server(_DPOP_RULES))
    assert world.send(world.token("bob"), call("proof")).status == 500


def test_AMappingNeedsAPolicyEngine() -> None:
    world = World(Server({"refund": coaz("can_refund", "invoice", "1"), "plain": None}))
    token = world.token()
    answer = world.send(token, call("refund"))
    assert answer.status == 500 and b"done" not in answer.body
    listed = world.send(token, rpc("tools/list")).body
    assert b"refund" not in listed and b"plain" in listed


def test_AResourceAddressMustBeInNormalForm() -> None:
    world = guarded()
    low = world.token("low")

    def read(uri: str) -> int:
        return world.send(low, rpc("resources/read", {"uri": uri})).status

    for uri in ("file:///docs/a/b", "file:///docs/my%20file", "note://AbC123", "file:///items/a"):
        assert read(uri) == 200, uri
    # A simple expression covers one segment.
    for uri in (
        "file:///items/a/b",
        "file:///docs/a/../secret",
        "file:///docs/%2e%2e/secret",
        "file:///docs/a%2Fb",
        "file:///docs/%61",
        "file:///docs//a",
        "file:///docs/a#x",
        "FILE:///docs/a",
        "file:///docs/a\\\\b",
    ):
        assert read(uri) == 403, uri


def test_ATemplateDoesNotBypassTheRuleOfAResource() -> None:
    world = guarded()
    low = world.token("low")

    def read(token: str, uri: str) -> int:
        return world.send(token, rpc("resources/read", {"uri": uri})).status

    assert read(world.boss(), "file:///docs/admin") == 200
    low = world.token("low")
    for uri in (
        "file:///docs/admin",
        "file:///docs/admin?x=1",
        "file:///docs/admin?",
        "file:///docs/admin/",
        "file:///docs/admin/?x",
        "file:///docs//admin",
        "file:///docs/admin//",
        "file:///docs/top%20secret",
        "file:///docs/top secret",
        "file:///docs/caf%C3%A9",
        "file:///docs/caf%c3%a9",
        "file:///docs/caf\\u00e9",
        "file:///docs/a b",
        "doc://secret/",
        "doc://./secret",
        "doc://../secret",
        "doc:///secret",
        "doc:/secret",
        "doc:secret",
        "doc://%2E/secret",
        "doc://%2e%2e/secret",
        "file:/docs/admin",
        "file://docs/admin",
    ):
        assert read(low, uri) == 403, uri


def test_ASpanCarriesTheReasonOfARefusal() -> None:
    codes: list[str] = []

    @contextmanager
    def listen(operation: str, attributes: dict[str, Any]) -> Iterator[None]:
        try:
            yield
        except ZitadelAuthError as error:
            codes.append(error.code)
            raise

    world = World(Server({"strong": create(login={"mfa": True})}))
    ada = world.token()
    stop = subscribe_operations(listen)
    try:
        for token, want in (
            (ada, "assurance_required"),
            (ada + "x", "token_invalid"),
            ("", "login_required"),
        ):
            world.send(token, call("strong"))
            assert codes[-1] == want
    finally:
        stop()


def test_AStatefulSessionWorksWithTheSDKClient() -> None:
    server = MCPServer("x")

    @server.tool(meta=create(scopes=["todos:do"]))
    def do() -> str:
        return "done"

    handler = ZitadelMcpAsgiHandler(server.streamable_http_app(host="0.0.0.0"))
    world = World(handler)  # type: ignore[arg-type]
    token = world.token(scope="todos:do")

    def send(request: Request) -> Response:
        request.headers.set("authorization", f"Bearer {token}")
        return world.endpoint.fetch(request)

    async def run() -> str:
        async with (
            mcp_http_client(send) as http,
            streamable_http_client(URL, http_client=http) as streams,
            ClientSession(streams[0], streams[1]) as session,
        ):
            await session.initialize()
            result = await session.call_tool("do", {})
            return result.content[0].text  # type: ignore[union-attr]

    try:
        assert asyncio.run(run()) == "done"
        assert b"todos:do" in world.endpoint.metadata().body
    finally:
        handler.close()


def test_AnEntryOfANewKindIsFoundAfterTheFirstRead() -> None:
    server = Server({"plain": None})
    world = World(server)
    ada = world.token()
    assert world.send(ada, call("plain")).status == 200
    server.prompts["late"] = None
    assert world.send(ada, rpc("prompts/get", {"name": "late"})).status == 200


def test_AnotherSiteIsRefused() -> None:
    world = guarded(origins=("https://app.example.com",))
    low = world.token("low")
    own = "https://tools.example.com"
    for sent, status in (
        ("https://evil.example", 403),
        ("null", 403),
        ("https://app.example.com", 200),
        (own, 200),
    ):
        assert world.send(low, rpc("tools/list"), {"origin": sent}).status == status, sent
    preflight = {"origin": "https://app.example.com", "access-control-request-method": "POST"}
    answer = world.send("", None, preflight, "OPTIONS")
    assert answer.status == 204
    assert answer.headers["access-control-allow-origin"] == "https://app.example.com"
    preflight["access-control-request-headers"] = "authorization, mcp-param-region, x-other"
    allowed = world.send("", None, preflight, "OPTIONS").headers["access-control-allow-headers"]
    for name in (
        "Authorization",
        "Content-Type",
        "Accept",
        "DPoP",
        "Last-Event-ID",
        "Mcp-Session-Id",
        "Mcp-Protocol-Version",
        "Mcp-Method",
        "Mcp-Name",
        "mcp-param-region",
    ):
        assert name in allowed, name
    assert "x-other" not in allowed
    preflight["origin"] = "https://evil.example"
    assert world.send("", None, preflight, "OPTIONS").status == 403


def test_Configuration() -> None:
    for options in (
        {"resource_url": ""},
        {"resource_url": "http://mcp.example.com/mcp"},
        {"body_limit": 1},
    ):
        with pytest.raises(ZitadelAuthError, match="config_invalid"):
            World(Server(), **options)


def test_DiscoveryDocumentsAndHosts() -> None:
    world = guarded()
    path = "https://tools.example.com/.well-known/oauth-protected-resource/mcp"
    document = world.endpoint.fetch(Request(path, "GET", Headers()))
    assert document.status == 200 and b"authorization_servers" in document.body
    evil = Headers({"host": "evil.example.com"})
    assert world.endpoint.fetch(Request(URL, "POST", evil, b"{}")).status == 421


def test_Gate() -> None:
    rules = {
        "open": create(public=True),
        "plain": None,
        "admin": create(roles=["admin", "owner"]),
        "scoped": create(scopes=["todos:delete"]),
        "strong": create(login={"mfa": True}),
        "team": create(team={"argument": "team_id"}),
        "broken": {"com.zitadel/access": {"public": "yes"}},
    }
    world = World(Server(rules))
    ada = world.token("ada", team="acme")
    boss = world.token(
        "boss", team="acme", roles=("owner",), amr=["pwd", "mfa"], scope="todos:delete"
    )
    twice = b'{"jsonrpc":"2.0","id":1,"method":"ping","method":"tools/call"}'
    huge = b'{"method":"' + b"a" * (2 << 20) + b'"}'
    for token, body, status, says in (
        ("", rpc("tools/list"), 200, "open"),
        ("", call("open"), 200, "open"),
        ("", call("plain"), 401, "resource_metadata"),
        (ada, call("plain"), 200, "plain"),
        (ada + "x", call("open"), 401, "invalid_token"),
        (ada, call("admin"), 403, ""),
        (boss, call("admin"), 200, "admin"),
        (ada, call("scoped"), 403, "insufficient_scope"),
        (boss, call("scoped"), 200, "scoped"),
        (ada, call("strong"), 401, "insufficient_user_authentication"),
        (boss, call("strong"), 200, "strong"),
        (ada, call("team", team_id="acme"), 200, "team"),
        (ada, call("team", team_id="evil"), 403, ""),
        (ada, call("nope"), 403, ""),
        (ada, call("broken"), 500, ""),
        (boss, twice, 400, ""),
        (ada, huge, 413, ""),
    ):
        answer = world.send(token, body)
        found = answer.body.decode() + challenge(answer)
        assert answer.status == status and says in found, (status, answer.status, found[:200])


def test_SubscriptionsAndCallersWithoutAToken() -> None:
    world = World(
        Server(
            {"admin": ADMIN, "broken": {"com.zitadel/access": {"public": "yes"}}},
            {"todo://secret": ADMIN},
        )
    )
    listen = rpc(
        "subscriptions/listen", {"notifications": {"resourceSubscriptions": ["todo://secret"]}}
    )
    assert world.send(world.token(), listen).status == 403
    # A broken rule is a fault of the server, also for a caller without a token.
    for name, status in (("nope", 401), ("broken", 500), ("admin", 401)):
        assert world.send("", call(name)).status == status, name


def test_TheChallengeNamesTheScopes() -> None:
    world = guarded(scopes=(ZitadelScope("todos:read"),))
    for token in ("", "x.y.z"):
        answer = world.send(token, call("plain"))
        assert answer.status == 401 and 'scope="todos:read"' in challenge(answer)


def test_TheNamedEntryIsTheOneThatIsChecked() -> None:
    world = guarded(Recording())
    low = world.token("low")
    for token, params, status in (
        ("", {"name": "secret", "ref": {"name": "open"}}, 401),
        (low, {"name": "secret", "ref": {"name": "plain"}}, 403),
        (low, {"name": "onlist", "arguments": {"ListId": "work"}}, 400),
    ):
        assert world.send(token, rpc("tools/call", params)).status == status, params


def test_TheRulesAreReadOnceAndAgainAfterAChange() -> None:
    server = Server({"plain": None})
    world = World(server)
    for _ in range(20):
        world.send("", call("nope"))
    # One read at first, and one more for each interval of the clock.
    assert server.lists <= 2
    server.lists = 0
    world.endpoint.changed()
    ada = world.token()
    for _ in range(3):
        assert world.send(ada, call("plain")).status == 200
    assert server.lists == 1
    server.tools["plain"] = ADMIN
    world.endpoint.changed()
    assert world.send(ada, call("plain")).status == 403


def test_DecisionOptions() -> None:
    def build(**options: Any) -> None:
        World(Server(), **options)

    pdp = "https://pdp.example.com"
    for options in ({"decider": Recording(), "authzen": pdp}, {"authzen": ""}):
        with pytest.raises(ZitadelAuthError, match="config_invalid"):
            build(**options)
    build(authzen=pdp)
    build(decider=Recording())


def test_AStreamThatIsRegisteredAfterAClaimEnds() -> None:
    endpoint = guarded(stateful=True).endpoint
    endpoint._auth.services.cache.put("claimed", "user:ada", 60)
    endpoint._auth.services.cache.put("open", "anonymous", 60)
    for key, ends in (("claimed", True), ("open", False)):
        stream, ended = Stream(), []
        stream.on_close(lambda ended=ended: ended.append(True))
        endpoint._watch(key, stream)
        assert bool(ended) is ends


@pytest.mark.parametrize(
    ("template", "uri"),
    [
        ("file:///{name}", "file:///a%2Fb"),
        ("file:///docs{?q,r}", "file:///docs?r=2&q=1"),
        ("file:///docs{?q}", "file:///docs"),
        ("file:///{+path}", "file:///a/b"),
    ],
)
def test_ATemplateMatchesWhatTheServerRoutes(template: str, uri: str) -> None:
    served = UriTemplate.parse(template).match(uri) is not None
    assert _template(template)(uri) is served
