# Try the Node library

You need Node 24 and pnpm. There are four programs: a web app (port 3000), an API (port 3001), an MCP server (port 3002) and a web app with the hosted login (port 3000). Each has its own page, linked here.

| Program | Start it | Page |
| --- | --- | --- |
| Web app with login | `make serve`, with the mock login server. Needs Docker. | [web](web/README.md) |
| API that accepts tokens | `pnpm start`, with the fake login server | [api](api/README.md) |
| MCP server | `make demo`, with the mock servers. Needs Docker. | [mcp](mcp/README.md) |
| Web app with the hosted login | `make serve`, with your own ZITADEL server | [hosted](hosted/README.md) |

Every program reads its values from a `.env` file in its own folder. Copy the `.env.example` file of the program, fill in the values and do not commit `.env`.
