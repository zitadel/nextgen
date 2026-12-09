[![codecov](https://codecov.io/gh/zitadel/nextgen/graph/badge.svg?token=PzTbkDryfs)](https://codecov.io/gh/zitadel/nextgen)

# Zitadel — next generation

The next generation of the Zitadel identity platform, built for developers
and AI agents alike: registration and login live in your app, under your
brand, while Zitadel guards the credentials, sessions, and tokens underneath.

> **Preview status:** This work rebuilds Zitadel's storage core and API
> surface, so it ships as a preview in its own repository and is intended to
> merge back into [zitadel/zitadel](https://github.com/zitadel/zitadel) as the
> foundation of a future major version. APIs, package surfaces, and docs are
> still in flux. This branch is agent-native: the MCP server is how you build
> and operate, the HTTP API is what your app calls at runtime, and the CLI is
> gone. The full story is in [VISION.md](VISION.md).

## Workflow front doors

### I am contributing to Zitadel

See [CONTRIBUTING.md](CONTRIBUTING.md) for contributor setup (including the
devcontainer), Turborepo commands, local checks, integration tests, source builds,
and release workflows. Agent-facing workspace rules live in
[AGENTS.md](AGENTS.md).

### I am adding Zitadel to my app

Your coding agent does it, through the Zitadel MCP server. Add the server to
the agent, sign in once, and ask for what you want:

```sh
claude mcp add --transport http zitadel https://preview.zitadel.com/api/v1/mcp
```

In Claude Code, run `/mcp` and sign in with your own Zitadel account. On the
consent screen, tick **Create and change** so the agent can create the project
and change how its users sign in; leave **Delete** unticked unless you want
the agent to delete things. Then ask, for example:

> Add sign-up and sign-in with Zitadel to my Next.js app.

The agent reads the server's skills (`skill://zitadel-nextjs/SKILL.md` and the
others the server lists as resources), creates the project, allows your app's
origin, writes `.env.local` and the pages, and checks the result. Any other MCP
client that speaks OAuth works the same way.

### I am an agent (or driving one)

The MCP endpoint (`/api/v1/mcp`) is the agent-facing surface. Its tools are the
server's operations, its resources are the skills that say how to use them,
`aggregateEvents` answers questions about what happened, and how a project's
users sign in is one document, the login config (`getLoginConfig`,
`applyLoginConfig`, `undoLoginConfig`), live on every origin as soon as it is
applied. There is no build or deploy step. [AGENTS.md](AGENTS.md) is for
agents contributing to this repository. The documentation site publishes
LLM-friendly text at `/docs/llms.txt`, `/docs/llms-full.txt`, and page-level
`.md` URLs.

Backends and CI call the small public HTTP API with the project's secret: the
flow API your app's sign-in runs on, sessions, and the runtime data your app
reads. The [API reference](apps/docs/content/docs/reference/api) lists exactly
those operations.

## Customer quick start

### Zitadel Cloud

Add the MCP server to your agent as above and ask it to add Zitadel to your
app. The project belongs to your team from the start, because you created it
signed in as yourself.

### Local

Run the server on your machine, with OAuth on so your agent can sign in to it:

```sh
NEXTGEN_OAUTH_ENABLED=true \
NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=true \
NEXTGEN_SERVER_DATA_DIR=.zitadel \
npx @zitadel/server@latest --migrate
```

Then point the agent at it:

```sh
claude mcp add --transport http zitadel-local http://localhost:8080/api/v1/mcp
```

The first sign-in to the MCP server lets you sign up as the local platform's first
person. The console at http://localhost:8080/ui/console/ is where you sign in
and consent; everything else is the agent's.

## Manual Docker quick start

Run the API and embedded UIs with Docker Compose when you want to inspect the
operator-style stack directly:

```sh
cd docs/operations
cp env.example .env
docker compose up -d
```

| Surface            | URL                               |
| ------------------ | --------------------------------- |
| Management console | http://localhost:8080/ui/console/ |
| Liveness probe     | http://localhost:8080/livez       |
| Readiness probe    | http://localhost:8080/readyz      |

A fresh Compose server has no project and no user yet, so this console shows
its setup prompt until you seed one (see
[docker-compose.md](docs/quick-start/docker-compose.md)) or an agent creates
one through `/api/v1/mcp`.

Details: [docs/quick-start/index.md](docs/quick-start/index.md). To build from source: [CONTRIBUTING.md](CONTRIBUTING.md).

## Documentation site

The documentation site lives in `apps/docs`: Fumadocs on Next.js, served
under `/docs`.

```sh
pnpm run docs
turbo run build --filter=@zitadel/docs
```

The docs app bundles the OpenAPI source into a generated reference, has
search, and publishes LLM-friendly text at `/docs/llms.txt`,
`/docs/llms-full.txt` and page-level `.md` URLs, and an MCP server at
`/docs/api/mcp`.

## Current status

This repository is pre-release. The Go `server` command serves the OpenAPI
surface and embeds the console at `/ui/console/`; the login lives in your app.
Releases are `0.x` previews on npm's `latest` tag, and until 1.0.0 a minor
release can carry a breaking change
([ADR 074](docs/adrs/074-preview-releases-on-0x.md)).

For product direction and the four pillars, see [VISION.md](VISION.md).

## CI

Pull requests are gated by the GitHub Actions context `full-pr`, shown in the
pull request UI as `ci / full-pr`. It runs, as far as the change reaches them,
generated-file checks, lint, type checks, builds, unit and browser tests, the
SQLite and Postgres lanes, the release's npm tarballs for all five server
platforms, and the end-to-end suites against them. Changesets version PRs run
the same check. The full step list is in
[CONTRIBUTING.md](CONTRIBUTING.md#what-ci-runs).

## Releases

Turborepo tasks build the artifacts (Go binaries, containers, archives) and the
draft GitHub Release; Changesets owns versions, npm publishing, and release
notes, with the public packages on one fixed release train. Build a local
snapshot with `pnpm run release:snapshot` (more in
[CONTRIBUTING.md](CONTRIBUTING.md)). To cut or recover a release, follow the
[release runbook](docs/runbooks/manual-release.md); for when to add a
changeset, see [`.changeset/README.md`](.changeset/README.md); for the
rationale, see [ADR 002](docs/adrs/002-multi-package-release-strategy.md) and
[ADR 089](docs/adrs/089-turborepo-task-runner.md).
