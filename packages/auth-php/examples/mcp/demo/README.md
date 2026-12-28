# To-do demo

An MCP server with to-do lists. It shows login and authorization without ZITADEL. The mock login server says who calls. OpenFGA says what the caller can do, and the server asks it through AuthZEN.

You need Docker, Python 3 and PHP 8.5 with Composer. All ports are on `localhost`: 8080 (mock), 8081 (OpenFGA) and 3002 (MCP server).

The users are `alice`, the owner of the list `groceries` who has nothing in `work`, and `bob`, an editor of `groceries` and the owner of `work`.

| Tool | Who can call it |
|---|---|
| `whoami` | Every logged-in user |
| `list_todos` | A token with the scope `todos:read` |
| `add_todo` | An editor of the list |
| `delete_todo` | An owner of the list |

The demo sets `visibleToEveryone`, so a client sees the four tools before it logs in; a call still needs a login.

The endpoint asks about the list that the call names. The tool `delete_todo` then looks for the to-do in that list only. Without this check, the owner of one list can delete a to-do of another list.

The to-dos are in a file in the temporary folder, because PHP forgets everything between two requests. Each new server process starts with the start data.

## How it is secured

All of it is in `../public/index.php`.

- `ZitadelMcpEndpoint` checks the token of every call and serves the discovery document at `/.well-known/oauth-protected-resource/mcp`.
- `list_todos` needs the scope `todos:read`, set with `scopes()`.
- `add_todo` and `delete_todo` ask OpenFGA through AuthZEN about the list in the arguments, set with `coaz()`.
- The sessions and the cache are in files, because PHP keeps no memory between two requests.

The [guide](../../../docs/mcp.md) explains each part.

## Try it

Run `make serve` in the `examples/mcp` folder, then use a second terminal in this folder.

The discovery document returns 200:

```sh
curl -i http://localhost:3002/.well-known/oauth-protected-resource/mcp
```

A call without a token returns 401. The `WWW-Authenticate` header names the discovery document:

```sh
curl -i http://localhost:3002/mcp -H 'Content-Type: application/json' -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"whoami","arguments":{}}}'
```

A token that is not valid returns 401:

```sh
curl -i http://localhost:3002/mcp -H 'Authorization: Bearer nonsense' -H 'Content-Type: application/json' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

A page of another origin gets 403:

```sh
curl -i http://localhost:3002/mcp -H 'Origin: https://evil.example' -H 'Content-Type: application/json' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

To call tools with a token, log in through your browser with the script of the demo:

```sh
python3 todo.py call whoami
```

## Run

Run these commands in the `examples/mcp` folder, the parent of this one:

```sh
composer install
docker compose -f demo/compose.yaml up -d --wait
export AUTHZEN_ENDPOINT="$(docker compose -f demo/compose.yaml run --rm -T seed)"
export ZITADEL_ISSUER=http://localhost:8080/zitadel
export ZITADEL_CLIENT_ID=todo-server
export ZITADEL_CLIENT_SECRET=demo-secret
php -S localhost:3002 public/index.php
```

These values work only with the mock. The file `.env.example` names the variables. PHP does not read `.env` itself.

In a second terminal, run the scenario:

```sh
python3 todo.py
```

To stop, press Ctrl+C in the server terminal. Then run this command:

```sh
docker compose -f demo/compose.yaml down
```
