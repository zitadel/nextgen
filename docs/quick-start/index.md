# Quick start

Run the Zitadel server locally and connect an agent to it through MCP. The
agent creates the project and sets how its users sign in; there is no CLI and
no build or deploy step.

## Prerequisites

- Node.js 24 or newer for `npx`

The server is the released `@zitadel/server` npm binary and does not need
Docker. With no database override it uses SQLite.

## Steps

```sh
NEXTGEN_OAUTH_ENABLED=true \
NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=true \
NEXTGEN_SERVER_DATA_DIR=.zitadel \
npx @zitadel/server@latest --migrate
```

`--migrate` brings the database up to date before the server starts. The
server listens on http://localhost:8080 and keeps its data in `.zitadel/`,
which does not belong in source control.

Point your agent at the MCP endpoint, for example with Claude Code:

```sh
claude mcp add --transport http zitadel-local http://localhost:8080/api/v1/mcp
```

The first sign-in to the MCP server lets you sign up as the server's first
person. Then ask the agent to add sign-up and sign-in to your app: it creates
the project (`createProject`), allows the app's origin, and changes how users
sign in with `applyLoginConfig`, which is live when the call returns.

Open the app and complete the browser proof:

```text
register a user -> log out -> log in with the same user -> profile shows Signed in
```

## Known Rough Edges

Open the app at exactly `http://localhost:<port>` (not `127.0.0.1` or a
Network URL). Origins are exact-match, and WebAuthn RP IDs are hostname-based,
so those spellings are not interchangeable.

## Local Runtime URLs

| Surface | URL |
| ------- | --- |
| API | http://localhost:8080/api/v1 |
| MCP | http://localhost:8080/api/v1/mcp |
| Console (sign-in, claim, consent, account) | http://localhost:8080/ui/console/ |
| Liveness probe | http://localhost:8080/livez |
| Readiness probe (checks the database) | http://localhost:8080/readyz |

## Manual Docker Compose

Use Docker Compose when you want to inspect the operator-style stack directly
or run Zitadel with a separate PostgreSQL container:

- [docker-compose.md](./docker-compose.md) — image tags, volumes, bootstrap users
- [configuration.md](./configuration.md) — `nextgen.yaml`, dialects (SQLite / PostgreSQL), and environment variables
- [../../CONTRIBUTING.md](../../CONTRIBUTING.md) — build the binary and image locally
