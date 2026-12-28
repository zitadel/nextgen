# To-do demo

An MCP server with to-do lists. It shows login and authorization without ZITADEL. The mock login server says who calls. OpenFGA says what the caller can do, and the server asks it through AuthZEN.

You need Docker, Python 3, `make` and the toolchain of one library. All ports are on `localhost`: 8080 (mock), 8081 (OpenFGA) and 3002 (MCP server).

| User | Groceries | Work |
|---|---|---|
| alice | owner | nothing |
| bob | editor | owner |

## Demo with a chat window

You need only Docker. There is no account and no API key. In this folder, run:

```sh
docker compose -f chat.yaml up
```

1. Open http://localhost:3000 and close the release notes. The chat has no tools yet.
2. Open http://localhost:3000/settings/admin/integrations. Press the plus button next to "Connectors", then "MCP".
3. Enter these values:

   | Field | Value |
   | --- | --- |
   | Name | `To-dos` |
   | Connection ID | `todos` |
   | URL | `http://localhost:3002/mcp` |
   | Auth | `OAuth 2.1 (Static)` |
   | Client ID | `todos` |
   | Client Secret | `demo-secret` |

4. Press "Register Client", then "Save".
5. Go to http://localhost:3000. The sign-in page opens. Press Bob.
6. Ask "Delete the milk". The server refuses, because Bob is not an owner of the list.
7. Press "Switch user" at the top, and press Alice.
8. Start a new chat and ask "Delete the milk". The server deletes it.

A `down` and `up` removes the connection, so you start at step 1 again.

The chat window is Open WebUI. The model is a free one of the Kilo gateway, which allows about 200 requests an hour for each IP address. The provider of a free model can keep what you type, so use demo data only. For another OpenAI-compatible service, copy `.env.example` to `.env` and set `MODEL_URL`, `MODEL_KEY` and `MODEL`. The chat demo runs the Go server only. To stop, press Ctrl+C and run `docker compose -f chat.yaml down`.

## One command

In the `examples/mcp` folder of one library, run:

```sh
make demo
```

It builds the MCP server, starts the login server and OpenFGA, and walks you through the story. Press Enter for each step, and sign in as `alice` or `bob` when the browser opens. At the end it stops everything. `make serve` starts only the servers, for your own MCP client. `make check` runs the story without a browser.

The next sections do the same steps by hand.

## Start the login server and OpenFGA

Run these commands in this folder:

```sh
docker compose up -d --wait
export AUTHZEN_ENDPOINT="$(docker compose run --rm -T seed)"
```

OpenFGA keeps its data in memory. After each restart of OpenFGA, run the second command again and start the MCP server again.

## Start the MCP server

In the same terminal, set the test values and start the server of one language. These values work only with the mock.

```sh
export ZITADEL_ISSUER=http://localhost:8080/zitadel
export ZITADEL_CLIENT_ID=todo-server
export ZITADEL_CLIENT_SECRET=demo-secret
(cd ../../auth-go/examples && GOWORK=off go run ./mcp)
```

## Run the scenario

Open a second terminal in this folder:

```sh
python3 todo.py
```

The script logs in as alice and as bob, and prints one line for each step. It ends with status 0 if each step gives the expected answer. In one step it pauses OpenFGA, and the server refuses the call.

## Try it yourself

Each command opens the login page of the mock in your browser. Type `alice` or `bob`, and leave the second field empty.

```sh
python3 todo.py list
python3 todo.py call add_todo listId=groceries title="Buy eggs"
python3 todo.py call delete_todo listId=groceries todoId=todo-1
```

## Use another MCP client

The mock accepts any client ID, but it has no dynamic client registration. In a client such as MCP Inspector, set a client ID of your choice (for example `todo-demo`) and the address `http://localhost:3002/mcp`. We did not test a third-party client. The client ID `no-scope` gives a token without `todos:read`.

## What the server must do

This part is the same for every language.

- Resource address: `http://localhost:3002/mcp`.
- Environment: `ZITADEL_ISSUER`, `ZITADEL_CLIENT_ID`, `ZITADEL_CLIENT_SECRET`, `AUTHZEN_ENDPOINT`.
- AuthZEN client: endpoint from `AUTHZEN_ENDPOINT`, ID encoding `openfga`, time limit 3 seconds.
- Start data: list `groceries` with to-do `g1` "Buy milk", list `work` with to-do `w1` "Write the report". New to-dos get the IDs `todo-1`, `todo-2` and so on.

| Tool | Arguments | Rule | Result text |
|---|---|---|---|
| `whoami` | none | none | the user ID |
| `list_todos` | none | scope `todos:read` | one line `<list> <id> <title>` for each to-do, `groceries` first |
| `add_todo` | `listId`, `title` | COAZ action `can_add_todo` on `list` `$params.arguments.listId` | `added <id> to <list>` |
| `delete_todo` | `listId`, `todoId` | COAZ action `can_delete_todo` on `list` `$params.arguments.listId` | `deleted <id> from <list>` |

A to-do that is not in the named list gives the tool error `to-do <id> is not in list <list>`. An unknown list in `add_todo` gives the tool error `there is no list <list>`. OpenFGA refuses such a call before the tool runs.

## Stop

Press Ctrl+C in the server terminal, then run `docker compose down`.
