# mcp

An MCP server at http://localhost:3002/mcp. The tool whoami needs the role admin.

Copy `.env.example` to `.env` and set the values. Then load the file into the environment and start the program:

```sh
set -a; . ./.env; set +a
go run .
```

Set `API_AUDIENCE` when the audience of your tokens is not the address of this program, for example to the ID of your Zitadel project.
