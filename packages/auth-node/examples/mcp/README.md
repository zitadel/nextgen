# mcp

Run `make demo` in this folder. It starts everything, walks you through the demo and stops everything at the end.

The to-do demo as an MCP server at http://localhost:3002/mcp. The mock server logs the callers in, and OpenFGA decides through AuthZEN who can add and delete. The [demo](../../../auth-testdata/demo/README.md) has the commands.

To start this server, run `pnpm install` and `pnpm turbo run build --filter=@zitadel/auth` in the repository. Then run `pnpm start` in this folder, with the variables of `.env.example` in the terminal or in `.env`.

## How it is secured

- `ZitadelMcpEndpoint` in `src/main.ts` checks the token before the MCP server sees a call. The token must name `http://localhost:3002/mcp` as its audience.
- `list_todos` has a rule with the scope `todos:read`.
- `add_todo` and `delete_todo` have a `coaz` mapping. The endpoint asks OpenFGA through AuthZEN about the list in the call.
- `delete_todo` looks for the to-do only in the list that the endpoint checked.

The [guide to secure an MCP server](../../docs/mcp.md) explains each step.

## Try it without a token

With the server running:

```sh
curl -i http://localhost:3002/.well-known/oauth-protected-resource/mcp
```

The answer is 200 and names the login server.

```sh
curl -i http://localhost:3002/mcp -H "content-type: application/json" -H "accept: application/json, text/event-stream" -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"whoami","arguments":{}}}'
```

The answer is 401.

## Tools

| Tool | Who can call it |
|---|---|
| `whoami` | Every logged-in user |
| `list_todos` | A token with the scope `todos:read` |
| `add_todo` | An editor of the list |
| `delete_todo` | An owner of the list |

A client sees all four tools before the login, because the endpoint has `visibleToEveryone`. Each call is still checked.

The endpoint asks about the list that the call names. The tool `delete_todo` then looks for the to-do in that list only. Without this check, the owner of one list can delete a to-do of another list.
