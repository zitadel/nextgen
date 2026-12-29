"""A small MCP server in memory, as the handler behind the gate in tests."""

from __future__ import annotations

import json
import uuid
from collections.abc import Sequence
from typing import Any

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.authzen.authzen import ZitadelEvaluation
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.permission.permission import ZitadelAnswer
from zitadel_auth.policy.endpoint import (
    ZitadelMcpAuthInfo,
    ZitadelMcpEndpoint,
    ZitadelMcpEndpointOptions,
)
from zitadel_auth.policy.policy import coaz, create
from zitadel_auth.port.transport import Headers, Request, Response, Stream
from zitadel_auth.testkit.fakes import ZitadelFakeUser
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer


class FakeMcpServer:
    def __init__(
        self,
        tools: dict[str, Any] | None = None,
        resources: dict[str, Any] | None = None,
        templates: dict[str, Any] | None = None,
        prompts: dict[str, Any] | None = None,
        session: str | None = None,
        canned: dict[Any, tuple[str, bytes]] | None = None,
    ) -> None:
        self.tools = tools or {}
        self.resources = resources or {}
        self.templates = templates or {}
        self.prompts = prompts or {}
        self.session = session
        self.canned = canned or {}

    def fetch(
        self,
        request: Request,
        auth_info: ZitadelMcpAuthInfo | None = None,
        parsed_body: Any = None,
    ) -> Response:
        headers = Headers({"content-type": "application/json"})
        if self.session and "mcp-session-id" not in request.headers:
            headers.set("mcp-session-id", self.session)
        if request.method == "DELETE":
            return Response(204, headers)
        if request.method != "POST":
            return Response(200, headers, b"{}")
        message = parsed_body or json.loads(request.body)
        if message.get("id") in self.canned:
            kind, text = self.canned[message["id"]]
            return Response(200, Headers({"content-type": kind}), text)

        def listed(field: str, key: str, entries: dict[str, Any]) -> dict[str, Any]:
            return {
                field: [
                    {key: name, "name": name, **({"_meta": meta} if meta else {})}
                    for name, meta in entries.items()
                ]
            }

        match message.get("method"):
            case "tools/list":
                result = listed("tools", "name", self.tools)
            case "resources/list":
                result = listed("resources", "uri", self.resources)
            case "resources/templates/list":
                result = listed("resourceTemplates", "uriTemplate", self.templates)
            case "prompts/list":
                result = listed("prompts", "name", self.prompts)
            case _:
                result = {"content": [{"type": "text", "text": "done"}]}
                name = (message.get("params") or {}).get("name")
                if name:
                    result["content"][0]["text"] = name
        body = {"jsonrpc": "2.0", "id": message.get("id"), "result": result}
        return Response(200, headers, json.dumps(body).encode())


URL = "https://tools.example.com/mcp"
ADMIN = create(roles=["admin"])


def rpc(method: str, params: dict[str, Any] | None = None) -> dict[str, Any]:
    return {"jsonrpc": "2.0", "id": 1, "method": method, "params": params or {}}


def call(name: str, **arguments: Any) -> dict[str, Any]:
    return rpc("tools/call", {"name": name, "arguments": arguments})


class Recording:
    def __init__(self, *deny: str) -> None:
        self.deny = set(deny)
        self.seen: list[ZitadelEvaluation] = []

    def evaluate(self, questions: Sequence[ZitadelEvaluation]) -> list[ZitadelAnswer]:
        self.seen += questions
        return [
            ZitadelAnswer(f"{q.resource.type}/{q.resource.id}" not in self.deny) for q in questions
        ]


class Server(FakeMcpServer):
    """With sessions, pages, a count of the lists it was asked for and open streams."""

    def __init__(self, *args: Any, stateful: bool = False, page: int = 0, **more: Any) -> None:
        super().__init__(*args, **more)
        self.stateful = stateful
        self.page = page
        self.lists = 0
        self.deleted: list[str] = []
        self.streams: list[Stream] = []

    def fetch(
        self,
        request: Request,
        auth_info: ZitadelMcpAuthInfo | None = None,
        parsed_body: Any = None,
    ) -> Response:
        if request.method == "DELETE":
            self.deleted.append(request.headers.get("mcp-session-id") or "")
        if request.method == "GET" and "mcp-session-id" not in request.headers:
            return Response(405)
        if request.method == "GET":
            stream = Stream()
            self.streams.append(stream)
            return Response(200, Headers({"content-type": "text/event-stream"}), stream=stream)
        message = parsed_body or (json.loads(request.body) if request.body else {})
        if message.get("method") == "tools/list":
            self.lists += 1
        answer = super().fetch(request, auth_info, parsed_body)
        if self.stateful and "mcp-session-id" not in request.headers:
            answer.headers.set("mcp-session-id", uuid.uuid4().hex)
        if self.page and str(message.get("method")).endswith("/list"):
            body = json.loads(answer.body)
            field = next(iter(body["result"]))
            entries = body["result"][field]
            start = int((message.get("params") or {}).get("cursor") or 0)
            body["result"] = {field: entries[start : start + self.page]}
            if start + self.page < len(entries):
                body["result"]["nextCursor"] = str(start + self.page)
            return Response(200, answer.headers, json.dumps(body).encode())
        return answer


class World:
    def __init__(self, server: Server, wiring: dict[str, Any] | None = None, **options: Any):
        self.server = server
        self.issuer = ZitadelFakeIssuer()
        self.auth = ZitadelAuth(
            self.issuer.config(),
            ZitadelAuthOptions(transport=self.issuer, clock=self.issuer.clock, **(wiring or {})),
        )
        options.setdefault("resource_url", URL)
        self.endpoint = ZitadelMcpEndpoint(self.auth, server, ZitadelMcpEndpointOptions(**options))

    def token(self, name: str = "ada", team: str = "", roles: tuple[str, ...] = (), **more: Any):
        claims = ZitadelFakeUser(name, team=team or "acme").claims()
        if not team:
            claims.pop("urn:zitadel:iam:user:resourceowner:id", None)
        if roles:
            granted = {r: {team or "acme": "x"} for r in roles}
            claims["urn:zitadel:iam:org:project:roles"] = granted
        self.issuer.claims = claims
        return self.issuer.token({"aud": [URL], "sid": None, "auth_time": self.now(), **more})

    def boss(self) -> str:
        return self.token("boss", team="acme", roles=("admin",))

    def now(self) -> int:
        return int(self.issuer.clock.now())

    def send(
        self,
        token: str,
        body: Any,
        headers: dict[str, str] | None = None,
        method: str = "POST",
    ) -> Response:
        sent = Headers(
            {"content-type": "application/json", "accept": "application/json, text/event-stream"}
        )
        if token:
            sent.set("authorization", f"Bearer {token}")
        for name, value in (headers or {}).items():
            sent.set(name, value)
        if not isinstance(body, bytes):
            body = json.dumps(body).encode() if body else b""
        return self.endpoint.fetch(Request(URL, method, sent, body))


def guarded(engine: Any = None, *, stateful: bool = False, **options: Any) -> World:
    def mapping(kind: str, id: str) -> dict[str, Any]:
        return coaz("use", kind, id) if engine is not None else {}

    tools = {
        "open": create(public=True),
        "plain": None,
        "secret": ADMIN,
        "both": {**create(public=True), **mapping("tool", "both")},
        "onlist": mapping("list", "$params.arguments.listId") or None,
    }
    resources: dict[str, Any] = {
        "file:///docs/admin": ADMIN,
        "file:///docs/top secret": ADMIN,
        "file:///docs/caf\u00e9": ADMIN,
        "file:///docs/a%20b": ADMIN,
        "doc://secret": ADMIN,
    }
    if engine is not None:
        resources["file:///mapped"] = mapping("doc", "mapped")
        options["decider"] = engine
    templates = dict.fromkeys(
        ["doc://{+path}", "file:///docs/{+name}", "file:///items/{name}", "note://{id}"]
    )
    return World(Server(tools, resources, templates, stateful=stateful), **options)


def names(response: Response) -> list[str]:
    result = json.loads(response.body)["result"]
    return sorted(e["name"] for e in next(iter(result.values())))


def challenge(response: Response) -> str:
    return "\n".join(response.headers.get_all("www-authenticate"))
