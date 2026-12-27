# Secure an MCP server

Run `make demo` in this folder. It starts everything, walks you through the demo and stops everything at the end.

A to-do list as an MCP server at http://localhost:3002/mcp. The mock login server says who calls, and OpenFGA says what the caller can do, through AuthZEN. The tools, rules, users and start data are in the [to-do demo](../../../auth-testdata/demo/README.md). This server behaves the same as the servers of the other languages.

You need Docker, Python 3 and Rust. The ports 8080, 8081 and 3002 on `localhost` must be free.

Run these commands in `packages/auth-testdata/demo`.

```sh
docker compose up -d --wait
export AUTHZEN_ENDPOINT="$(docker compose run --rm -T seed)"
export ZITADEL_ISSUER=http://localhost:8080/zitadel
export ZITADEL_CLIENT_ID=todo-server
export ZITADEL_CLIENT_SECRET=demo-secret
(cd ../../auth-rust && cargo run -p zitadel-auth-example-mcp)
```

These values work only with the mock. The server reads the variables of its process, and [.env.example](.env.example) lists their names.

In a second terminal in the same folder, run the scenario.

```sh
python3 todo.py
```

Press Ctrl+C in the server terminal to stop it. Then run `docker compose down`.

## What the server protects

| Tool | Rule |
| --- | --- |
| `whoami` | a valid token |
| `list_todos` | the scope `todos:read` |
| `add_todo` | the policy `can_add_todo` on the list |
| `delete_todo` | the policy `can_delete_todo` on the list, and the tool refuses a to-do of another list |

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
