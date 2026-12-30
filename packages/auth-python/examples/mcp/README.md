# mcp

Run `make serve` in this folder. It starts the to-do server at http://localhost:3002/mcp. First copy [.env.example](.env.example) to `.env` and fill it in, and use a ZITADEL instance whose tokens carry the scopes below.

The to-do server is an MCP server. The library checks the scope of each tool before the call reaches it.

| Tool | Scope it needs |
|---|---|
| `whoami` | Every logged-in user |
| `list_todos` | `todos:read` |
| `add_todo` | `todos:write` |
| `delete_todo` | `todos:delete` |

## How it is secured

- The gate (`mcp(auth, handler, options)`) checks every token. A call without one gets 401 with the address of the metadata.
- `list_todos`, `add_todo` and `delete_todo` have a scope policy. A token without the scope gets 403 `insufficient_scope`.

The page [docs/mcp.md](../../docs/mcp.md) explains each step.
