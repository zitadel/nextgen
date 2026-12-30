# MCP example

A to-do list as an MCP server at http://localhost:3002/mcp, on the official MCP C# SDK, protected by `UseZitadelMcp`. The tools need the scopes `todos:read` to list, `todos:write` to add and `todos:delete` to delete.

| Tool | Who can call it |
|---|---|
| `whoami` | Every logged-in user |
| `list_todos` | A token with the scope `todos:read` |
| `add_todo` | A token with the scope `todos:write` |
| `delete_todo` | A token with the scope `todos:delete` |

## How it is secured

All of it is in `Program.cs`. `UseZitadelMcp` puts `ZitadelMcpEndpoint` in front of `MapMcp`. It checks the token of every call, serves `/.well-known/oauth-protected-resource/mcp`, and reads the scope rules from the `_meta` of each tool.

## Run it

You need the .NET SDK. Copy `.env.example` to `.env` and fill it in, with a ZITADEL instance whose tokens carry those scopes, then run this command in this folder:

```sh
make serve
```

`make serve` loads `.env` and runs `dotnet run`, which starts the server at http://localhost:3002/mcp.
