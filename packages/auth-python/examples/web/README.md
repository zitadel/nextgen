# web

A web application that logs users in. It keeps the sessions in memory, so a restart logs everybody out. A back-channel logout message of the server (`/auth/backchannel-logout`) ends a session. Open http://localhost:3000 after the start.

Copy `.env.example` to `.env` and set the values. Then load the file into the environment and start the program:

```sh
set -a; . ./.env; set +a
uv run --all-extras python main.py
```

The page http://localhost:3000/token shows your access token, for a try of the API and the MCP server. Do not copy that page into a real application.

## Quick start

Run `make serve` in this folder. It starts the mock login server and the application on <http://localhost:3000>. You do not need a `.env` file for this.
