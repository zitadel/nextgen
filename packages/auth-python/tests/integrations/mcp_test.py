import json

from mcp.server.mcpserver import MCPServer

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.integrations.mcp import ZitadelMcpAsgiHandler
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.policy.endpoint import ZitadelMcpEndpoint, ZitadelMcpEndpointOptions
from zitadel_auth.policy.policy import roles
from zitadel_auth.port.web import Headers, Request
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_URL = "https://tools.example.com/mcp"


def test_TheGateReadsTheRulesOfTheOfficialServer() -> None:
    server = MCPServer("todos")

    @server.tool(meta=roles("admin"))
    def purge() -> str:
        return "purged"

    @server.tool()
    def plain() -> str:
        return "plain"

    app = server.streamable_http_app(stateless_http=True, json_response=True, host="0.0.0.0")
    handler = ZitadelMcpAsgiHandler(app)
    issuer = ZitadelFakeIssuer()
    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
    gate = ZitadelMcpEndpoint(
        auth,
        handler,
        ZitadelMcpEndpointOptions(resource_url=_URL, audiences=[issuer.client_id]),
    )

    def call(name: str) -> int:
        headers = Headers(
            {
                "authorization": f"Bearer {issuer.token({})}",
                "content-type": "application/json",
                "accept": "application/json, text/event-stream",
            }
        )
        body = {"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": name}}
        return gate.fetch(Request(_URL, "POST", headers, json.dumps(body).encode())).status

    try:
        assert call("plain") == 200
        assert call("purge") == 403
    finally:
        handler.close()
