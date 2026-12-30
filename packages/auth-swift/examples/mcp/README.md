# MCP example

A to-do list as an MCP server, protected by `ZitadelMcpEndpoint` with the official MCP Swift SDK and Hummingbird. The tools need the scopes `todos:read` to list, `todos:write` to add and `todos:delete` to delete.

| Command | What it does |
| --- | --- |
| `make serve` | Starts the server at `http://localhost:3002/mcp`. |

It needs the variables of `.env.example`, in a `.env` file in this folder, and a ZITADEL instance whose tokens carry those scopes. Do not commit `.env`.
