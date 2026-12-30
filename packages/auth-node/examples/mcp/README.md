# mcp

A to-do list as an MCP server at http://localhost:3002/mcp. `ZitadelMcpEndpoint` checks the token of each call against the scopes of the tool, and the tools need the scopes `todos:read` to list, `todos:write` to add and `todos:delete` to delete.

To start this server, run `pnpm install` and `pnpm turbo run build --filter=@zitadel/auth` in the repository. Then run `make serve` in this folder, or `pnpm start`, with the variables of `.env.example` in the terminal or in `.env`. The tokens must carry those scopes, so use a ZITADEL instance that grants them.

## How it is secured

- `ZitadelMcpEndpoint` in `src/main.ts` checks the token before the MCP server sees a call. The token must name `http://localhost:3002/mcp` as its audience.
- `list_todos` has a rule with the scope `todos:read`.
- `add_todo` has a rule with the scope `todos:write`.
- `delete_todo` has a rule with the scope `todos:delete`.
- `delete_todo` looks for the to-do only in the list that the call names, so a to-do of another list is not found.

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
| `add_todo` | A token with the scope `todos:write` |
| `delete_todo` | A token with the scope `todos:delete` |

A client sees all four tools before the login, because the endpoint has `visibleToEveryone`. Each call is still checked.
