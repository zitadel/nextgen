# mcp

A to-do list as an MCP server at http://localhost:3002/mcp, protected by `policy.Serve`. The tools need the scopes `todos:read` to list, `todos:write` to add and `todos:delete` to delete.

Run `make serve` in this folder to start the server. It needs the variables of [.env.example](.env.example), in a `.env` file in this folder, and a ZITADEL instance whose tokens carry those scopes.

| Tool | Who can call it |
|---|---|
| `whoami` | Every logged-in user |
| `list_todos` | A token with the scope `todos:read` |
| `add_todo` | A token with the scope `todos:write` |
| `delete_todo` | A token with the scope `todos:delete` |

## How it is secured

- `policy.Serve` checks every token. A call without one gets 401 with the address of the metadata.
- Each tool has a scope policy. A token without the scope of the tool gets 403 `insufficient_scope`.

The page [docs/mcp.md](../../docs/mcp.md) explains each step and has `curl` commands for this server.
