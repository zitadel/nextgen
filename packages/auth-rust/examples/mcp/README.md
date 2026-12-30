# Secure an MCP server

A to-do list as an MCP server at http://localhost:3002/mcp. The login server says who calls, and the scopes in the token say what the caller can do. The tools need the scopes `todos:read` to list, `todos:write` to add and `todos:delete` to delete.

You need Rust, and the port 3002 on `localhost` must be free. The variables of [`.env.example`](.env.example) must be in a `.env` file in this folder, and the ZITADEL instance must issue tokens that carry those scopes.

Run these commands in this folder.

```sh
make serve
```

Press Ctrl+C to stop the server.

## What the server protects

| Tool | Rule |
| --- | --- |
| `whoami` | a valid token |
| `list_todos` | the scope `todos:read` |
| `add_todo` | the scope `todos:write` |
| `delete_todo` | the scope `todos:delete` |

The example sets `visible_to_everyone(true)`, so a client sees all tools before the login. A call still needs a token and passes the rules. Do not copy this setting if your tool names must stay private.

## Check without a token

With the server running, the metadata answers 200 and a tool call answers 401.

```sh
curl -i http://localhost:3002/.well-known/oauth-protected-resource/mcp
```

```sh
curl -i http://localhost:3002/mcp -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_todos","arguments":{}}}'
```

The [guide](../../docs/mcp.md) explains each rule.
