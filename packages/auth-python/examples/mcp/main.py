"""A to-do list as an MCP server, with the official MCP SDK.

The login server says who calls. The gate of the library asks OpenFGA through
AuthZEN what the caller may do.
"""

import os

import uvicorn
from mcp.server.mcpserver import Context, MCPServer
from mcp.types import CallToolResult, TextContent

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.authzen.authzen import ZitadelAuthZenConfig, ZitadelAuthZenDecider
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.integrations.mcp import ZitadelMcpAsgiHandler, auth_info, mcp_asgi_app
from zitadel_auth.policy.endpoint import ZitadelMcpEndpointOptions, caller, mcp
from zitadel_auth.policy.policy import arg, coaz, create

# The address is the same for the demo server of every language.
RESOURCE = "http://localhost:3002/mcp"

lists = {"groceries": [("g1", "Buy milk")], "work": [("w1", "Write the report")]}
added = 0
server = MCPServer("todo-demo", version="1")


def text(value: str, error: bool = False) -> CallToolResult:
    return CallToolResult(content=[TextContent(type="text", text=value)], is_error=error)


@server.tool(description="Says who you are.")
def whoami(context: Context) -> CallToolResult:
    principal = caller(auth_info(context))
    return text("" if principal is None else str(principal.id))


@server.tool(description="Lists the to-dos of all lists.", meta=create(scopes=["todos:read"]))
def list_todos() -> CallToolResult:
    return text("\n".join(f"{name} {id} {title}" for name in lists for id, title in lists[name]))


def on_list(action: str) -> dict[str, object]:
    """Asks whether the caller has the permission on the list of the call."""
    return coaz(action, "list", arg("listId"))


@server.tool(
    description="Adds a to-do. Editors of the list can do this.", meta=on_list("can_add_todo")
)
def add_todo(listId: str, title: str) -> CallToolResult:  # noqa: N803 (the wire name)
    global added
    if listId not in lists:
        return text(f"there is no list {listId}", error=True)
    added += 1
    lists[listId].append((f"todo-{added}", title))
    return text(f"added todo-{added} to {listId}")


@server.tool(
    description="Deletes a to-do. Owners of the list can do this.", meta=on_list("can_delete_todo")
)
def delete_todo(listId: str, todoId: str) -> CallToolResult:  # noqa: N803
    # The gate checked the list only, so a to-do of another list must not be found.
    for index, (id, _) in enumerate(lists.get(listId, [])):
        if id == todoId:
            del lists[listId][index]
            return text(f"deleted {todoId} from {listId}")
    return text(f"to-do {todoId} is not in list {listId}", error=True)


def main() -> None:
    auth = ZitadelAuth(ZitadelAuthConfig.from_env(os.environ))
    endpoint = os.environ.get("AUTHZEN_ENDPOINT")
    if not endpoint:
        raise SystemExit("AUTHZEN_ENDPOINT is not set")
    # A direct call to OpenFGA needs encoded IDs.
    decider = ZitadelAuthZenDecider(
        auth, ZitadelAuthZenConfig(endpoint=endpoint, id_encoding="openfga", timeout=3)
    )
    app = server.streamable_http_app(stateless_http=True, json_response=True, host="0.0.0.0")
    gate = mcp(
        auth,
        ZitadelMcpAsgiHandler(app),
        ZitadelMcpEndpointOptions(resource_url=RESOURCE, decider=decider),
    )
    uvicorn.run(mcp_asgi_app(gate), host="localhost", port=3002)


if __name__ == "__main__":
    main()
