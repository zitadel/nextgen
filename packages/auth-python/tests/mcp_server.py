"""A small MCP server in memory, as the handler behind the gate in tests."""

from __future__ import annotations

import json
from typing import Any

from zitadel_auth.policy.endpoint import ZitadelMcpAuthInfo
from zitadel_auth.port.web import Headers, Request, Response


class FakeMcpServer:
    def __init__(
        self,
        tools: dict[str, Any] | None = None,
        resources: dict[str, Any] | None = None,
        templates: dict[str, Any] | None = None,
        prompts: dict[str, Any] | None = None,
        session: str | None = None,
    ) -> None:
        self.tools = tools or {}
        self.resources = resources or {}
        self.templates = templates or {}
        self.prompts = prompts or {}
        self.session = session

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
