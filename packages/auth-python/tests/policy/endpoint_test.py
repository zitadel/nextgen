import asyncio
import base64
import json
from collections.abc import Iterator
from contextlib import contextmanager
from typing import Any

import pytest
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
    Server,
    World,
    call,
    challenge,
    guarded,
    names,
    rpc,
)

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.credential.token import ZitadelAccessToken
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.identifier.identifier import ZitadelResourceUrl, ZitadelScope
from zitadel_auth.integrations.mcp import ZitadelMcpAsgiHandler, mcp_http_client
from zitadel_auth.jose.jose import ZitadelPemSigner
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.permission.permission import ZitadelAnswer, ZitadelQuestion
from zitadel_auth.policy.endpoint import (
    ZitadelMcpAuthInfo,
    ZitadelMcpEndpoint,
    ZitadelMcpEndpointOptions,
    _template,
    caller,
)
from zitadel_auth.policy.policy import create
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.transport import Headers, Request, Response, Stream
from zitadel_auth.proof.dpop import ZitadelDPoPChecker, ZitadelDPoPSender
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.telemetry.telemetry import subscribe_operations
from zitadel_auth.testkit.fakes import ZitadelFakeUser
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_MCP = {
    "rules": {
        "open": {"public": True},
        "plain": None,
        "admin": {"roles": ["admin", "owner"]},
        "scoped": {"scopes": ["todos:delete"]},
        "strong": {"login": {"mfa": True}},
        "team": {"team": {"argument": "team_id"}},
        "broken": {"public": "yes"},
    },
    "callers": {
        "ada": {"team": "acme", "roles": [], "scopes": [], "mfa": False},
        "boss": {
            "team": "acme",
            "roles": ["admin", "owner"],
            "scopes": ["todos:delete"],
            "mfa": True,
        },
        "lead": {"team": "acme", "roles": ["owner"], "scopes": [], "mfa": False},
    },
    "malformedRules": [
        {"rols": ["a"]},
        {"public": "false"},
        {"roles": [""]},
        {"login": {"maxAgeSeconds": 0}},
        {"callers": []},
        {"callers": ["robot"]},
        {"public": True, "roles": ["a"]},
        "public",
        None,
    ],
    "cases": [
        {
            "name": "list without a token",
            "caller": None,
            "status": 200,
            "body": {"jsonrpc": "2.0", "id": 1, "method": "tools/list"},
            "contains": "open",
        },
        {
            "name": "public without a token",
            "caller": None,
            "status": 200,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "open", "arguments": {}},
            },
        },
        {
            "name": "no token",
            "caller": None,
            "status": 401,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "plain", "arguments": {}},
            },
            "contains": "resource_metadata",
        },
        {
            "name": "unknown tool without a token",
            "caller": None,
            "status": 401,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "nope", "arguments": {}},
            },
        },
        {
            "name": "token",
            "caller": "ada",
            "status": 200,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "plain", "arguments": {}},
            },
        },
        {
            "name": "no role",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "admin", "arguments": {}},
            },
        },
        {
            "name": "role",
            "caller": "boss",
            "status": 200,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "admin", "arguments": {}},
            },
        },
        {
            "name": "one of two roles",
            "caller": "lead",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "admin", "arguments": {}},
            },
        },
        {
            "name": "no scope",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "scoped", "arguments": {}},
            },
            "contains": "insufficient_scope",
        },
        {
            "name": "scope",
            "caller": "boss",
            "status": 200,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "scoped", "arguments": {}},
            },
        },
        {
            "name": "weak login",
            "caller": "ada",
            "status": 401,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "strong", "arguments": {}},
            },
            "contains": "insufficient_user_authentication",
        },
        {
            "name": "strong login",
            "caller": "boss",
            "status": 200,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "strong", "arguments": {}},
            },
        },
        {
            "name": "own team",
            "caller": "ada",
            "status": 200,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "team", "arguments": {"team_id": "acme"}},
            },
        },
        {
            "name": "other team",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "team", "arguments": {"team_id": "evil"}},
            },
        },
        {
            "name": "unknown tool",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "nope", "arguments": {}},
            },
        },
        {
            "name": "unknown resource subscription",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "subscriptions/listen",
                "params": {"notifications": {"resourceSubscriptions": ["todo://x"]}},
            },
        },
        {
            "name": "unknown completion reference",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "completion/complete",
                "params": {"ref": {"type": "ref/other"}},
            },
        },
        {
            "name": "subscribe to unknown resource",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/subscribe",
                "params": {"uri": "todo://x"},
            },
        },
        {
            "name": "broken rule",
            "caller": "ada",
            "status": 500,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": "broken", "arguments": {}},
            },
        },
        {
            "name": "repeated key",
            "caller": "boss",
            "status": 400,
            "request": '{"jsonrpc":"2.0","id":1,"method":"ping","method":"tools/call"}',
        },
        {
            "name": "key in another case",
            "caller": "boss",
            "status": 400,
            "request": '{"jsonrpc":"2.0","id":1,"Method":"tools/call"}',
        },
        {
            "name": "name in another case",
            "caller": "boss",
            "status": 400,
            "request": '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"NAME":"admin"}}',
        },
        {
            "name": "batch",
            "caller": "boss",
            "status": 400,
            "request": '[{"jsonrpc":"2.0","id":1,"method":"ping"}]',
        },
        {
            "name": "resources/subscribe on a protected resource",
            "caller": "ada",
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/subscribe",
                "params": {"uri": "todo://secret"},
            },
            "status": 403,
        },
        {
            "name": "resources/unsubscribe on a protected resource",
            "caller": "ada",
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/unsubscribe",
                "params": {"uri": "todo://secret"},
            },
            "status": 403,
        },
        {
            "name": "resources/read on a protected resource",
            "caller": "ada",
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "todo://secret"},
            },
            "status": 403,
        },
        {
            "name": "completion on a protected prompt",
            "caller": "ada",
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "completion/complete",
                "params": {
                    "ref": {"type": "ref/prompt", "name": "audit"},
                    "argument": {"name": "a", "value": ""},
                },
            },
            "status": 403,
        },
        {
            "name": "protected prompt",
            "caller": "ada",
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "prompts/get",
                "params": {"name": "audit"},
            },
            "status": 403,
        },
        {
            "name": "protected prompt with the role",
            "caller": "boss",
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "prompts/get",
                "params": {"name": "audit"},
            },
            "status": 200,
        },
        {
            "name": "invalid UTF-8",
            "caller": "boss",
            "requestBase64": "eyJqc29ucnBjIjoiMi4wIiwiaWQiOjEsIm1ldGhvZCI6InRvb2xzL2NhbGwiLCJwYXJhbXMiOnsibmFtZSI6ImFkbf9pbiJ9fQ==",
            "status": 400,
        },
        {
            "name": "completion on a protected resource template",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "completion/complete",
                "params": {
                    "ref": {"type": "ref/resource", "uri": "todo://item/{id}"},
                    "argument": {"name": "id", "value": "1"},
                },
            },
        },
        {
            "name": "read of a protected resource template",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "todo://item/7"},
            },
        },
        {
            "name": "a template serves another address",
            "caller": "ada",
            "status": 200,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "doc://public"},
            },
        },
        {
            "name": "the static resource with the role",
            "caller": "boss",
            "status": 200,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "doc://secret"},
            },
        },
        {
            "name": "another spelling of a static resource: doc://secret/",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "doc://secret/"},
            },
        },
        {
            "name": "another spelling of a static resource: doc://secret?x=1",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "doc://secret?x=1"},
            },
        },
        {
            "name": "another spelling of a static resource: doc://./secret",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "doc://./secret"},
            },
        },
        {
            "name": "another spelling of a static resource: doc://../secret",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "doc://../secret"},
            },
        },
        {
            "name": "another spelling of a static resource: doc:///secret",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "doc:///secret"},
            },
        },
        {
            "name": "another spelling of a static resource: doc:/secret",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "doc:/secret"},
            },
        },
        {
            "name": "another spelling of a static resource: doc:secret",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "doc:secret"},
            },
        },
        {
            "name": "another spelling of a static resource: doc://%2E/secret",
            "caller": "ada",
            "status": 403,
            "body": {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "resources/read",
                "params": {"uri": "doc://%2E/secret"},
            },
        },
    ],
    "resources": {"doc://secret": {"roles": ["owner"]}, "todo://secret": {"roles": ["owner"]}},
    "prompts": {"audit": {"roles": ["owner"]}},
    "resourceTemplates": {"doc://{+path}": {}, "todo://item/{id}": {"roles": ["owner"]}},
}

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
                "team_id": team,
                "roles": caller["roles"],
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
    endpoint = guarded(stateful=True).endpoint
    endpoint._auth.services.cache.put("claimed", "user:ada", 60)
    endpoint._auth.services.cache.put("open", "anonymous", 60)
    for key, ends in (("claimed", True), ("open", False)):
        stream, ended = Stream(), []
        stream.on_close(lambda ended=ended: ended.append(True))
        endpoint._watch(key, stream)
        assert bool(ended) is ends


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


def test_ASessionBelongsToOneClientOfItsUser() -> None:
    world = guarded(stateful=True)
    first = world.token("ada", client_id="first")
    second = world.token("ada", client_id="second")
    again = world.token("ada", client_id="first", jti="again")
    for opener in ("", first):
        session = _open(world, opener)
        for token, status in ((first, 200), (second, 404), (again, 200)):
            assert world.send(token, call("plain"), session).status == status, opener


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


def test_AToolThatNeedsDPoP_answers_429_to_a_user_with_too_many_unexpired_proofs() -> None:
    proofs = (_checker(allow_bearer=True, max_proofs_per_user=1),)
    world = World(Server(_DPOP_RULES), proofs=proofs)
    sender, bound = _bound(world)
    _dpop(world, sender, "DPoP", bound, "plain")
    answer = _dpop(world, sender, "DPoP", bound, "plain")
    assert answer.status == 429
    assert answer.headers.get("retry-after") == "5"
    assert answer.headers.get("www-authenticate") is None


def test_ADPoPRuleNeedsAChecker() -> None:
    world = World(Server(_DPOP_RULES))
    assert world.send(world.token("bob"), call("proof")).status == 500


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
    # A template matches here what the server routes to it.
    for template, uri in (
        ("file:///{name}", "file:///a%2Fb"),
        ("file:///docs{?q,r}", "file:///docs?r=2&q=1"),
        ("file:///docs{?q}", "file:///docs"),
        ("file:///{+path}", "file:///a/b"),
    ):
        served = UriTemplate.parse(template).match(uri) is not None
        assert _template(template)(uri) is served, template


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


def test_ServesItsMetadataWithTheScopesOfTheRules() -> None:
    world = World(Server({"scoped": create(scopes=["todos:delete"])}))
    path = "https://tools.example.com/.well-known/oauth-protected-resource/mcp"
    document = world.endpoint.fetch(Request(path, "GET", Headers()))
    body = json.loads(document.body)
    assert document.status == 200
    assert body["resource"] == URL and body["scopes_supported"] == ["todos:delete"]


def test_RefusesAnotherHostAndFindsNoStreamForAGETWithoutAToken() -> None:
    world = guarded()
    evil = Headers({"content-type": "application/json", "host": "evil.example"})
    body = json.dumps(rpc("ping")).encode()
    assert world.endpoint.fetch(Request(URL, "POST", evil, body)).status == 421
    assert world.endpoint.fetch(Request(URL, "GET", Headers())).status == 405


def test_LetsAnybodyListAndCallPublicTools() -> None:
    world = guarded()
    assert world.send("", rpc("tools/list")).status == 200
    assert b"open" in world.send("", call("open")).body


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
        "boss", team="acme", roles=("admin", "owner"), amr=["pwd", "mfa"], scope="todos:delete"
    )
    lead = world.token("lead", team="acme", roles=("owner",))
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
        (lead, call("admin"), 403, ""),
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
    world = guarded()
    low = world.token("low")
    for token, params, status in (
        ("", {"name": "secret", "ref": {"name": "open"}}, 401),
        (low, {"name": "secret", "ref": {"name": "plain"}}, 403),
    ):
        assert world.send(token, rpc("tools/call", params)).status == status, params


def test_AMisspelledArgumentIsRefusedWith400() -> None:
    world = World(Server({"team": create(team={"argument": "team_id"})}))
    ada = world.token("ada", team="acme")
    assert world.send(ada, call("team", team_id="acme", Team_Id="acme")).status == 400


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


@pytest.mark.parametrize(
    ("setting", "options"),
    [
        ("metadataUrl", {"metadata_url": "https://other.example/x"}),
        ("callers", {"callers": []}),
        ("origins", {"origins": ["not an origin"]}),
        ("visibleToEveryone", {"visible_to_everyone": "yes"}),
    ],
)
def test_ConfigurationRefusesEachWrongSetting(setting: str, options: dict[str, Any]) -> None:
    with pytest.raises(ZitadelAuthError) as refused:
        World(Server(), **options)
    assert refused.value.code == "config_invalid" and setting in str(refused.value)


@pytest.mark.parametrize(
    ("resource", "host", "status"),
    [
        ("https://mcp.example.com/mcp", "mcp.example.com:443", 200),
        ("https://mcp.example.com:443/mcp", "mcp.example.com", 200),
        ("http://localhost:80/mcp", "localhost", 200),
        ("http://[::1]:80/mcp", "[::1]", 200),
        ("http://[::1]/mcp", "[::1]:80", 200),
        ("https://mcp.example.com/mcp", "mcp.example.com:80", 421),
        ("https://mcp.example.com/mcp", "mcp.example.com:8443", 421),
    ],
)
def test_ServesToTheHostWith(resource: str, host: str, status: int) -> None:
    gate = Gate(FakeMcpServer(), _MCP["callers"], resource_url=resource)
    headers = Headers({"content-type": "application/json", "host": host})
    body = json.dumps(rpc("tools/list")).encode()
    assert gate.endpoint.fetch(Request(resource, "POST", headers, body)).status == status


def test_TakesATokenForThePortlessFormOfAnAddressWithTheDefaultPort() -> None:
    resource = ZitadelResourceUrl.from_string("https://mcp.example.com:443/mcp")
    gate = Gate(FakeMcpServer(), _MCP["callers"], resource_url=resource, audiences=None)
    token = gate.token("ada", {"aud": ["https://mcp.example.com/mcp"]})
    headers = Headers({"content-type": "application/json", "authorization": f"Bearer {token}"})
    body = json.dumps(rpc("ping")).encode()
    assert gate.endpoint.fetch(Request(resource, "POST", headers, body)).status == 200


def test_KeepsTheAddressAsTheAudienceOfAnEmptyList() -> None:
    gate = Gate(FakeMcpServer(), _MCP["callers"], audiences=[])
    body = json.dumps(rpc("ping")).encode()
    assert gate.send("ada", body, claims={"aud": [_URL]}).status == 200


def test_TakesAConfiguredHostWithTheDefaultPort() -> None:
    gate = Gate(FakeMcpServer(), _MCP["callers"], hosts=["Other.example:443"])
    headers = Headers({"content-type": "application/json", "host": "other.example"})
    answer = gate.endpoint.fetch(
        Request(_URL, "POST", headers, json.dumps(rpc("tools/list")).encode())
    )
    assert answer.status == 200


def test_AWrongAudienceIsRefusedAndAMachineIsNotAUser() -> None:
    world = guarded()
    wrong = world.token("ada", aud=["https://other.example/mcp"])
    assert world.send(wrong, call("plain")).status == 401
    world.issuer.claims = ZitadelFakeUser("robot").as_service().claims()
    machine = world.issuer.token({"aud": [URL], "sid": None, "auth_time": world.now()})
    assert world.send(machine, call("plain")).status == 403


def test_AnEmptyAuthorizationHeaderIsNoToken() -> None:
    world = guarded()
    assert world.send("", call("plain"), {"authorization": ""}).status == 401


def test_AnUnknownMethodThatNamesAnEntryIsRefused() -> None:
    world = guarded()
    assert world.send(world.token("ada"), rpc("tools/run", {"name": "plain"})).status == 403


@pytest.mark.parametrize(
    ("body", "status"),
    [(b"[]", 400), (b'{"a":"' + b"x" * 70_000 + b'"}', 413)],
)
def test_ABodyIsRefusedWhenEmptyOrLargerThanItsLimit(body: bytes, status: int) -> None:
    world = World(Server(), body_limit=64 * 1024)
    assert world.send("", body).status == status


def test_ABoundTokenWithoutACheckerIsRefused() -> None:
    world = guarded()
    token = world.token("ada", cnf={"jkt": "x"})
    assert world.send(token, call("plain")).status == 401


def test_AResourceURIWithATabIsRefused() -> None:
    world = guarded()
    low = world.token("low")
    for uri in ("file:///docs/adm\tin", "file:///docs/admin\t"):
        assert world.send(low, rpc("resources/read", {"uri": uri})).status == 403, uri


def test_ASubscriptionWithANonTextURIIsRefused() -> None:
    world = World(Server({"admin": ADMIN}, {"todo://secret": ADMIN}))
    listen = rpc("subscriptions/listen", {"notifications": {"resourceSubscriptions": [1]}})
    assert world.send(world.token(), listen).status == 400


@pytest.mark.parametrize(("count", "status"), [(19, 200), (20, 400)])
def test_ASubscriptionListenTakesAtMost19Resources(count: int, status: int) -> None:
    world = World(Server({}, {"todo://x": None}))
    uris = ["todo://x"] * count
    listen = rpc("subscriptions/listen", {"notifications": {"resourceSubscriptions": uris}})
    assert world.send(world.token(), listen).status == status


@pytest.mark.parametrize("uri", ["note://payroll?x", "note://payroll#x"])
def test_ATemplateRuleAppliesToAQueryOrFragment(uri: str) -> None:
    world = World(Server(templates={"note://{id}": ADMIN}))
    assert world.send("", rpc("resources/read", {"uri": uri})).status == 401
    assert world.send(world.token("low"), rpc("resources/read", {"uri": uri})).status == 403


def test_AResourceReadNamesItsEntryNotItsRef() -> None:
    world = guarded()
    params = {"uri": "file:///docs/admin", "ref": {"uri": "file:///items/a"}}
    assert world.send("", rpc("resources/read", params)).status == 401


def test_AMissingLoginNamesTheAcrValue() -> None:
    world = World(Server({"strong": create(login={"mfa": True}), "admin": ADMIN}))
    answer = world.send(world.token("ada"), call("strong"))
    assert answer.status == 401
    assert "insufficient_user_authentication" in challenge(answer)
    assert 'acr_values="mfa"' in challenge(answer)
    assert challenge(world.send(world.token("ada"), call("admin"))) == ""


def test_AnonymousRefusalNamesTheScopeOfTheRule() -> None:
    world = World(Server({"scoped": create(scopes=["todos:delete"])}))
    answer = world.send("", call("scoped"))
    assert answer.status == 401 and 'scope="todos:delete"' in challenge(answer)


def test_AWrongAudienceNamesTheConfiguredScope() -> None:
    world = guarded(scopes=(ZitadelScope("todos:read"),))
    answer = world.send(world.token("ada", aud=["https://other.example/mcp"]), call("plain"))
    assert answer.status == 401 and 'scope="todos:read"' in challenge(answer)


def test_UnknownEntriesAreReadAgainAfterASecond() -> None:
    world = World(Server({"plain": None}))
    world.send("", call("nope"))
    first = world.server.lists
    for _ in range(5):
        world.send("", call("nope"))
    assert world.server.lists == first
    world.issuer.clock.advance(1)
    world.send("", call("nope"))
    assert world.server.lists == first + 1


@pytest.mark.parametrize("origin", ["https://app.example.com", "https://tools.example.com"])
def test_AnAllowedBrowserReadsTheAnswer(origin: str) -> None:
    world = guarded(origins=("https://app.example.com",))
    answer = world.send(world.token("low"), rpc("tools/list"), {"origin": origin})
    assert answer.status == 200
    assert answer.headers.get("access-control-allow-origin") == origin


def test_AnotherSchemeOfAnAllowedOriginIsRefused() -> None:
    world = guarded(origins=("https://app.example.com",))
    sent = {"origin": "http://tools.example.com"}
    assert world.send(world.token("low"), rpc("tools/list"), sent).status == 403


def test_ARefusalOf401Or403HasAnEmptyBody() -> None:
    world = guarded()
    wrong = world.token("ada", aud=["https://other.example/mcp"])
    cases = (("", "plain", 401), (world.token("ada"), "scoped", 403), (wrong, "plain", 401))
    for token, name, status in cases:
        answer = world.send(token, call(name))
        assert answer.status == status and answer.body == b"", name


def test_CallerReturnsOnlyAPrincipalTheGateWrote() -> None:
    principal = guarded().auth.dialect.principal({"sub": "u"}, None)
    info = ZitadelMcpAuthInfo(token="t", client_id="c", scopes=[], extra={"principal": principal})
    assert caller(info) is principal
    forged = {"principal": {"id": "u"}}
    assert caller(ZitadelMcpAuthInfo(token="t", client_id="c", scopes=[], extra=forged)) is None
    assert caller(None) is None


class Decides:
    """A custom decider that answers the kinds it names with one outcome, or fails."""

    def __init__(self, answers: tuple[str, ...], outcome: bool | Exception) -> None:
        self.answers = answers
        self.outcome = outcome

    def decide(self, questions: list[ZitadelQuestion]) -> list[ZitadelAnswer]:
        if isinstance(self.outcome, Exception):
            raise self.outcome
        return [ZitadelAnswer(allowed=self.outcome is True) for _ in questions]


def _decided(answers: tuple[str, ...], outcome: bool | Exception) -> World:
    server = Server(
        {"admin": ADMIN, "scoped": create(scopes=[ZitadelScope("todos:delete")]), "plain": None},
        {"file:///docs/admin": ADMIN},
        prompts={"ask": ADMIN},
    )
    return World(server, wiring={"decider": Decides(answers, outcome)})


@pytest.mark.parametrize(("outcome", "status"), [(False, 403), (True, 200)])
def test_ACustomDeciderAnswersARoleOfATool(outcome: bool, status: int) -> None:
    world = _decided(("role",), outcome)
    assert world.send(world.boss(), call("admin")).status == status


@pytest.mark.parametrize(("outcome", "status"), [(False, 403), (True, 200)])
def test_ACustomDeciderAnswersARoleOfAResource(outcome: bool, status: int) -> None:
    world = _decided(("role",), outcome)
    body = rpc("resources/read", {"uri": "file:///docs/admin"})
    assert world.send(world.boss(), body).status == status


@pytest.mark.parametrize(("outcome", "status"), [(False, 403), (True, 200)])
def test_ACustomDeciderAnswersARoleOfAPrompt(outcome: bool, status: int) -> None:
    world = _decided(("role",), outcome)
    assert world.send(world.boss(), rpc("prompts/get", {"name": "ask"})).status == status


@pytest.mark.parametrize(("outcome", "status"), [(False, 403), (True, 200)])
def test_ACustomDeciderAnswersAScopeOfATool(outcome: bool, status: int) -> None:
    world = _decided(("scope",), outcome)
    token = world.token("ada", team="acme", scope="todos:delete")
    assert world.send(token, call("scoped")).status == status


def test_ACustomDeciderRefusesAScopeWithTheChallenge() -> None:
    world = _decided(("scope",), False)
    token = world.token("ada", team="acme", scope="todos:delete")
    assert 'error="insufficient_scope"' in challenge(world.send(token, call("scoped")))


@pytest.mark.parametrize(("outcome", "listed"), [(False, False), (True, True)])
def test_ACustomDeciderHidesARoleFromTheList(outcome: bool, listed: bool) -> None:
    world = _decided(("role",), outcome)
    assert ("admin" in names(world.send(world.boss(), rpc("tools/list")))) is listed


def test_ACustomDeciderHidesAHeldScopeFromTheList() -> None:
    world = _decided(("scope",), False)
    token = world.token("ada", team="acme", scope="todos:delete")
    assert "scoped" not in names(world.send(token, rpc("tools/list")))


@pytest.mark.parametrize(("outcome", "listed"), [(False, False), (True, True)])
def test_ACustomDeciderListsAScopeThatTheTokenLacksOnlyWhenItAllows(
    outcome: bool, listed: bool
) -> None:
    world = _decided(("scope",), outcome)
    assert (
        "scoped" in names(world.send(world.token("ada", team="acme"), rpc("tools/list")))
    ) is listed


class FailsOnce:
    """A custom decider that fails temporarily on its first question only."""

    answers = ("scope",)

    def __init__(self) -> None:
        self.calls = 0

    def decide(self, questions: list[ZitadelQuestion]) -> list[ZitadelAnswer]:
        self.calls += 1
        if self.calls == 1:
            raise ZitadelAuthError("server_unavailable")
        return [ZitadelAnswer(allowed=True) for _ in questions]


def test_ATemporaryFailureOfTheDeciderDuringAClaimIsNotAnsweredAnonymously() -> None:
    world = World(
        Server({"plain": None}, stateful=True),
        wiring={"decider": FailsOnce()},
        scopes=("todos:read",),
    )
    session = _open(world, "")
    response = world.send(world.token("ada", team="acme"), call("plain"), session)
    assert response.status == 503


def test_ACustomDeciderThatAnswersOnlyRolesKeepsTheBuiltInScopeCheck() -> None:
    world = _decided(("role",), False)
    token = world.token("ada", team="acme", scope="todos:delete")
    assert world.send(token, call("scoped")).status == 200
    assert world.send(world.token("ada", team="acme"), call("scoped")).status == 403


def test_ACustomDeciderThatAnswersOnlyScopesKeepsTheBuiltInRoleCheck() -> None:
    world = _decided(("scope",), False)
    assert world.send(world.boss(), call("admin")).status == 200


def test_ATemporaryFailureOfTheDecisionIsAnsweredAsAGuardAnswersIt() -> None:
    world = _decided(("role",), ZitadelAuthError("server_unavailable"))
    response = world.send(world.boss(), call("admin"))
    assert response.status == 503
    assert response.headers.get("retry-after") == "5"


def test_ACustomDeciderThatFailsDeniesWhenTheFailureIsNotTemporary() -> None:
    world = _decided(("role",), RuntimeError("boom"))
    assert world.send(world.boss(), call("admin")).status == 403


def test_ATokenWithoutATeamHoldsNoRoleEvenWhenTheDeciderAllows() -> None:
    world = _decided(("role",), True)
    token = world.token("ada", roles=("admin",))
    assert world.send(token, call("admin")).status == 403
