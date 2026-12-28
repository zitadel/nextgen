# mcp

Run `make demo` in this folder. It starts everything, walks you through the demo and stops everything at the end. `make serve` starts only the servers, and `make check` runs the story without a browser.

The to-do demo as an MCP server at http://localhost:3002/mcp, on the official MCP C# SDK. The mock server logs the callers in, and OpenFGA decides through AuthZEN who can add and delete. The [demo](../../../auth-testdata/demo/README.md) describes the users and the data.

| Tool | Who can call it |
|---|---|
| `whoami` | Every logged-in user |
| `list_todos` | A token with the scope `todos:read` |
| `add_todo` | An editor of the list |
| `delete_todo` | An owner of the list |

## How it is secured

All of it is in `Program.cs`. `UseZitadelMcp` puts `ZitadelMcpEndpoint` in front of `MapMcp`. It checks the token of every call, serves `/.well-known/oauth-protected-resource/mcp`, and reads the rules from the `_meta` of each tool.

## Run by hand

You need Docker, Python 3 and the .NET SDK. Run these commands in this folder:

```sh
docker compose -f ../../../auth-testdata/demo/compose.yaml up -d --wait
export AUTHZEN_ENDPOINT="$(docker compose -f ../../../auth-testdata/demo/compose.yaml run --rm -T seed)"
export ZITADEL_ISSUER=http://localhost:8080/zitadel
export ZITADEL_CLIENT_ID=todo-server
export ZITADEL_CLIENT_SECRET=demo-secret
dotnet run
```

These values work only with the mock. In a second terminal, run `python3 ../../../auth-testdata/demo/todo.py`. To stop, press Ctrl+C, then run `docker compose -f ../../../auth-testdata/demo/compose.yaml down`.
