# mcp

Run `make demo` in this folder. It starts everything, walks you through the demo and stops everything at the end.

The to-do demo as an MCP server at http://localhost:3002/mcp. The mock server logs the callers in, and OpenFGA decides through AuthZEN who can add and delete. The commands are in this file, and the scripts are in [demo](../demo).

| Tool | Who can call it |
|---|---|
| `whoami` | Every logged-in user |
| `list_todos` | A token with the scope `todos:read` |
| `add_todo` | An editor of the list |
| `delete_todo` | An owner of the list |

## How it is secured

- The gate (`mcp(auth, handler, options)`) checks every token. A call without one gets 401 with the address of the metadata.
- `list_todos` has a scope policy. A token without the scope gets 403 `insufficient_scope`.
- `add_todo` and `delete_todo` have a COAZ mapping. A denied call gets the JSON-RPC error -32001.

The page [docs/mcp.md](../../docs/mcp.md) explains each step and has `curl` commands for this server. `make check` runs the whole story without a browser.

## The list of a call

The endpoint asks about the list that the call names. The tool `delete_todo` then looks for the to-do in that list only. Without this check, the owner of one list can delete a to-do of another list.
