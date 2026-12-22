# Cells: the router's rules and a local stack

[`router.json`](router.json) is how one public origin reaches a deployment
with cells (ADR 103 §8, §11): the `platform` (`NEXTGEN_ROLE=platform`, with
its built-in cell `eu1` in the same process) and the remote cell `us1`
(`NEXTGEN_ROLE=cell`). The router is `apps/api/cmd/cloud-router`, the one
that routes the hosted cloud by `vercel.json`; this file uses the same
format. Each server still refuses the other side's paths with
`421 cell.misdirected`, so a wrong rule fails loudly instead of serving.

## Run the prototype locally

[`docker-compose.yaml`](docker-compose.yaml) runs the whole topology on one
machine, built from this checkout by [`Dockerfile`](Dockerfile) (the server
with the console embedded at `/console`, and the router). Only Docker is
needed; the first build takes several minutes. `NODE_IMAGE` and `GO_IMAGE`
name other build images, such as a mirror's.

```sh
docker compose -f deploy/cells/docker-compose.yaml up --build
```

or `pnpm cells:up`, which starts it in the background, waits for the
bootstrap and prints its output. When the `bootstrap` service exits it prints the console URL, the
root's email and password, a personal access token, and the CLI and `curl`
commands to try. Print them again with
`docker compose -f deploy/cells/docker-compose.yaml run --rm bootstrap`.

| Service       | What it is                                                                                                                     | Port              |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------ | ----------------- |
| `data`        | one-shot: makes `deploy/cells/.data/state/`, where the bootstrap keeps the root's login and tokens                             | —                 |
| `root`        | one-shot: mints the root account's password and the document the platform imports ([`bootstrap.mjs`](bootstrap.mjs) `root`)    | —                 |
| `platform-db` | Postgres for the platform and `eu1`, its data in a volume                                                                      | `127.0.0.1:15432` |
| `us1-db`      | Postgres for `us1`, its data in a volume                                                                                       | `127.0.0.1:15433` |
| `platform`    | `NEXTGEN_ROLE=platform` with the built-in cell `eu1`, Postgres in `platform-db`, the console at `/console`                     | `127.0.0.1:8081`  |
| `router`      | `cmd/cloud-router` with `router.json`: the one public origin                                                                   | `8080`            |
| `enroll`      | one-shot: signs the root in, adds `us1` (`POST /api/v1/platform/cells`) and leaves its join token in `.data/state/`            | —                 |
| `us1`         | `NEXTGEN_ROLE=cell`, Postgres in `us1-db`; joins the platform with that token at its first start                               | `127.0.0.1:8082`  |
| `bootstrap`   | one-shot: gives the root's personal team the default residency `us1`, mints the root a personal access token, prints what next | —                 |

Every server's public base is `http://localhost:8080`, the router's origin:
the router forwards the Host unchanged. Use only that origin from a browser,
the CLI or a script; `8081` and `8082` reach one server each, for checking
what a server answers on its own. `CELLS_PORT`, `CELLS_PLATFORM_PORT` and
`CELLS_US1_PORT` move the ports.

Once it is up, through the router:

```sh
curl -s http://localhost:8080/api/v1/platform/residencies   # eu1 and us1
curl -s -X POST http://localhost:8080/api/v1/projects -H 'X-Client-Region: us' \
  -H 'content-type: application/json' -d '{"name":"demo"}'   # proj_us1_…, unclaimed
pnpm run cli -- login --server http://localhost:8080
pnpm run cli -- project create --server http://localhost:8080 --residency us1 \
  --name demo --origin http://localhost:3000            # signed in, claimed at once
```

`--server` goes after the command. A script signs in without a browser
with the root's personal access token, as `ZITADEL_TOKEN` for the CLI or
`Authorization: Bearer` for the API, or as `bootstrap.mjs` does: the
platform's login flow with the publishable key from `/console/runtime.json`,
then `POST /api/v1/platform/sessions/exchange` for a session cookie. The
root's login and token stay in `deploy/cells/.data/state/`:

```sh
cat deploy/cells/.data/state/root.json deploy/cells/.data/state/root.pat
```

Each server has a Postgres of its own, as a cell in another region would:
`platform-db` holds the platform and `eu1`, `us1-db` holds `us1`. Their data
is in Docker volumes, not on your disk, and both answer on the host while
the stack runs (user and password `zitadel`, the tables in the schema
`zitadel_nextgen`). `CELLS_PLATFORM_DB_PORT` and `CELLS_US1_DB_PORT` move
the ports.

```sh
psql 'postgres://zitadel:zitadel@localhost:15432/zitadel?options=-csearch_path%3Dzitadel_nextgen'   # the platform and eu1
psql 'postgres://zitadel:zitadel@localhost:15433/zitadel?options=-csearch_path%3Dzitadel_nextgen'   # us1
# without psql on the host:
docker compose -f deploy/cells/docker-compose.yaml exec -e PGOPTIONS=--search_path=zitadel_nextgen us1-db psql -U zitadel
```

The steps are idempotent: `up` again reuses the volumes and `.data/` and
changes nothing.
Stop with `docker compose -f deploy/cells/docker-compose.yaml down`
(`pnpm cells:down`). To start over, delete the databases and the root
account with it: `down -v`, then `rm -rf deploy/cells/.data` (the files may
need `sudo` on Linux). `stop platform` and `start platform` (or
`us1`) take one server away and back. A stack whose `us1` never joined after
`enroll` added it cannot recover the one-time join token (valid 15 minutes):
start over.

## Check it end to end

`pnpm e2e:cells` builds the stack from this checkout, runs the scenarios in
[`e2e/cells`](../../e2e/cells/src/cells.spec.ts) against it and takes it
down. Its stack runs as its own Compose project, `nextgen-cells-e2e`, with
its own databases and its state in `deploy/cells/.data-e2e/`, emptied before
the run and after it, never those of a stack you started. It refuses a stack
that is already up: `CELLS_E2E_REUSE=1` tests that one and leaves it, and
`CELLS_E2E_KEEP=1` leaves up the one the run started (stop it with
`docker compose -p nextgen-cells-e2e -f deploy/cells/docker-compose.yaml down -v`). The scenarios stop and start `platform`.

## Running the router

```sh
cd apps/api && go build -o nextgen-router ./cmd/cloud-router
ROUTER_CONFIG=deploy/cells/router.json \
ROUTER_SERVICES=platform=http://platform:8080,us1=http://us1:8080 \
PORT=8080 ./nextgen-router
```

`ROUTER_SERVICES` must name both services: a rule whose service it lacks is
skipped, and its requests fall through to the platform.

## The rules

The first matching rule wins, in this order:

1. **Refused**: `/_cp/…` and `/_cell/…` answer the router's own `404`.
   These are the server-to-server calls (ADR 103 §7); a cell reaches the
   platform at `NEXTGEN_CELL_PLATFORM_URL`, on the internal network.
2. **A us1 project's search and secret**: `/api/v1/platform/search` with
   `?project_id=proj_us1_<id>` goes to us1, which holds what it searches. A
   bearer that is a us1 project's secret (`bearer_project`) takes
   `/api/v1/projects/query` and a us1 project's `role_assignments`,
   `members` and `invitations` to us1: only us1 can open the secret, and it
   forwards the access requests to the platform with its word for it (ADR
   103 §5).
3. **Platform**: `/api/v1/platform/…` (residencies, teams,
   `users/me/teams`, sessions), `/api/v1/mcp…`, `/api/v1/projects/query`,
   any project's `role_assignments`, `members` and `invitations`, and
   `/console/…` (sign-in and `runtime.json`; a server's default
   `console_path`, `/ui/console`, reaches the platform by rule 6). The
   API's root alias (the same paths without `/api/v1`) routes the same way.
4. **us1**: a `proj_us1_<id>` project's paths: `/api/v1/projects/{id}/…`
   (its claim window and completion and its MCP endpoint included),
   `/oauth/…` and `/.well-known/…` with the id as one segment.
5. **Create**, `POST /api/v1/projects`:
   - `?residency=us1` goes to us1; any other `residency` to the platform
     (eu1, or the platform's `400 proj.residency_unknown`);
   - else an `X-Client-Region` of `us` (any case) goes to us1;
   - else the platform's eu1. A signed-in person whose team's default names
     another cell gets a `307` to the same path with `?residency=` naming
     it, which the first rule then sends there. A named residency that
     still reaches another cell is `421 cell.misdirected`: the rule is
     wrong, and a redirect would only repeat it.
6. **Everything else** goes to the platform: probes, the OpenAPI document,
   IdP callbacks, `eu1` projects, and ids that name an unknown cell or none,
   which the platform answers with `421` or `404`.

Before forwarding, the router drops every `X-Zitadel-*` header the client
sent, such as `X-Zitadel-Cell-Assertion`, except `X-Zitadel-CSRF` (a cookie
session's writes) and `X-Zitadel-Login-Path` (the SDK proxy's login page).

`X-Client-Region` is the client's country as a load balancer in front sets
it (Google Cloud: `X-Client-Region: {client_region}`). Without one, as in
Docker Compose, the client sends it itself; it only picks a cell for a
create, so a spoofed value costs nothing.

## Rule format

`vercel.json`'s rewrites, plus what the router adds (see
[`main.go`](../../apps/api/cmd/cloud-router/main.go)):

- `has`: `{"type": "host" | "header" | "query", "key", "value"}`, all of
  which must match. `value` is an anchored regular expression over the
  key's first value; without it the key need only be present.
  `{"type": "bearer_project", "value"}` is the router's own: the bearer is
  a sealed token whose protected header names a project matching `value`.
  Nothing is decrypted; the cell checks the secret.
- `methods`: the methods a rule applies to.
- `destination`: `{"service": name}`, or `{"status": code}` for an answer
  of the router's own.
- `dropRequestHeaders` (an entry ending in `*` is a prefix) and
  `keepRequestHeaders`.

## Checks

`go test ./cmd/cloud-router` in `apps/api` checks every rule above, and
routes every operation of the OpenAPI document against `api.SideOfPath`
(`internal/api/side.go`): a path that side.go gives a cell must reach the
cell its id names, everything else the platform. Change a side in side.go
and this file together.
