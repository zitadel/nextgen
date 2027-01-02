# MCP example

A to-do list as an MCP server, served by `zitadelMcp` of the library's MCP adapter and protected by the guard of its resource. The tools need the scopes `todos:read` to list, `todos:write` to add and `todos:delete` to delete.

| Command | What it does |
| --- | --- |
| `make serve` | Starts the server at `http://localhost:3002/mcp`. |

It needs the variables of `.env.example`, in a `.env` file in this folder, and a ZITADEL instance whose tokens carry those scopes. The library reads Nextgen (ZITADEL v5) by default; for a ZITADEL v4 server, pass `ZitadelV4Dialect()` to `ZitadelAuthOptions.builder().dialect(...)`. The metadata at `/.well-known/oauth-protected-resource/mcp` lists the three scopes.

The adapter guards the whole endpoint: a call without a valid token is refused with 401, before the Kotlin MCP server sees it. It does not filter the tool list by scope, so each tool checks its scope itself and answers a caller that lacks it with an error result.
