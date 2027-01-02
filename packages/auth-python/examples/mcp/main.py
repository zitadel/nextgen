"""A to-do list as an MCP server, with the official MCP SDK.

The login server says who calls. The gate of the library checks the scopes that
each tool asks for before the SDK sees the call.
"""

import os
from typing import Annotated

import uvicorn
from mcp.server.mcpserver import Context, MCPServer
from mcp.types import CallToolResult, TextContent
from pydantic import Field

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig
from zitadel_auth.integrations.mcp import ZitadelMcpAsgiHandler, auth_info, mcp_asgi_app
from zitadel_auth.policy.endpoint import ZitadelMcpEndpointOptions, caller, mcp
from zitadel_auth.policy.policy import create

# The address is the same for the example server of every language.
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


@server.tool(description="Adds a to-do.", meta=create(scopes=["todos:write"]))
def add_todo(
    listId: Annotated[str, Field(description="the ID of the list")],  # noqa: N803
    title: Annotated[str, Field(description="what there is to do")],
) -> CallToolResult:
    global added
    if listId not in lists:
        return text(f"there is no list {listId}", error=True)
    added += 1
    lists[listId].append((f"todo-{added}", title))
    return text(f"added todo-{added} to {listId}")


@server.tool(description="Deletes a to-do.", meta=create(scopes=["todos:delete"]))
def delete_todo(
    listId: Annotated[str, Field(description="the ID of the list")],  # noqa: N803
    todoId: Annotated[str, Field(description="the ID of the to-do in that list")],  # noqa: N803
) -> CallToolResult:
    for index, (id, _) in enumerate(lists.get(listId, [])):
        if id == todoId:
            del lists[listId][index]
            return text(f"deleted {todoId} from {listId}")
    return text(f"to-do {todoId} is not in list {listId}", error=True)


def main() -> None:
    auth = ZitadelAuth(ZitadelAuthConfig.from_env(os.environ))
    app = server.streamable_http_app(stateless_http=True, json_response=True, host="0.0.0.0")
    gate = mcp(
        auth,
        ZitadelMcpAsgiHandler(app),
        ZitadelMcpEndpointOptions(resource_url=RESOURCE),
    )
    uvicorn.run(mcp_asgi_app(gate), host="localhost", port=3002)


if __name__ == "__main__":
    main()
