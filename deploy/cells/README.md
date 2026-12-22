# Cells: the list of cells, its URL map and a local stack

[`cells.json`](cells.json) lists a deployment with cells (ADR 103 §8, §11):
the `platform` (`NEXTGEN_ROLE=platform`, with its built-in cell `eu1` in the
same process) and each remote cell, here `us1` (`NEXTGEN_ROLE=cell`).
[`urlmap.json`](urlmap.json) is the URL map generated from it, which routes
one public origin to them. On Google Cloud the global load balancer runs it;
locally `apps/api/cmd/cloud-router` runs the same file. Each server still
refuses the other side's paths with `421 cell.misdirected`, so a wrong rule
fails loudly instead of serving.

## Add a cell

1. Add it to `cells.json`: `{"id", "jurisdiction", "region", "nearest"}`.
   Keep `nearest` `false` until the cell is verified and active, so that no
   create without a residency lands in it yet.
2. Regenerate the URL map:
   `cd apps/api && go test ./cmd/cloud-router -run TestCellsURLMapMatchesTheCommittedFile -update`
   (or `go run ./cmd/cloud-router cells-urlmap ../../deploy/cells/cells.json`).
3. Give the router the cell's service in `ROUTER_SERVICES`; it refuses to
   start without one for every cell.

No rule names a cell by hand: the generator writes each cell's rules, and
`go test ./cmd/cloud-router` checks them against the servers with a second
cell added.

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
| `router`      | `cmd/cloud-router` running `urlmap.json`: the one public origin                                                                | `8080`            |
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
ROUTER_URLMAP=../../deploy/cells/urlmap.json \
ROUTER_SERVICES=platform=http://platform:8080,us1=http://us1:8080 \
PORT=8080 ./nextgen-router
```

`ROUTER_SERVICES` names each cell's service: the platform's (`platform`,
which serves `eu1`) and one per remote cell, named after it.

## The rules

The URL map can match only what Google's global load balancer matches:
path prefixes, full paths and templates, header and query values, no
regular expressions. So a project's cell is read from its id's prefix
(`proj_us1_…`) and a project secret's from its clear-text prefix
(`zs_us1_…`). The first rule by priority wins:

1. **Refused**: `/_cp/…` and `/_cell/…` answer `404`. These are the
   server-to-server calls (ADR 103 §7); a cell reaches the platform at
   `NEXTGEN_CELL_PLATFORM_URL`, on the internal network.
2. **A search naming its project in the query**,
   `/api/v1/platform/search?project_id=…`, goes to the platform, which
   answers `421` naming the cell when it is another one's. A project's
   search is at its own path, `/api/v1/projects/{id}/search`.
3. **A remote cell's project secret** (`Authorization: Bearer zs_us1_…`)
   takes its project's paths, `/api/v1/projects/query` and
   `/api/v1/platform/search` to its cell: only that cell can open it, and
   it forwards the access requests to the platform with its word for it
   (ADR 103 §5). A secret minted before the prefix existed reaches the
   platform there, which answers `421` naming the cell; rotating it mints
   one with the prefix.
4. **Platform**: any project's `role_assignments`, `members` and
   `invitations`.
5. **A remote cell's project**: `/api/v1/projects/proj_us1_…`, its issuer
   `/oauth/proj_us1_…` and its metadata under `/.well-known/…`.
6. **Create**, `POST /api/v1/projects`: `?residency=us1` goes to us1; any
   other `residency` to the platform (eu1, or the platform's
   `400 proj.residency_unknown`); none to `cells-nearest`, the platform and
   every cell marked `nearest`. The load balancer picks the nearest
   healthy one; the router picks the cell whose `jurisdiction` the
   client's `X-Client-Region` names (`us`), else the platform. A signed-in
   person whose team's default names another cell gets a `307` to the same
   path with `?residency=` naming it, which this rule then sends there. A
   named residency that still reaches another cell is
   `421 cell.misdirected`: the rule is wrong, and a redirect would only
   repeat it.
7. **Everything else** goes to the platform: `/platform/…`, `/mcp`,
   `/console/…`, probes, the OpenAPI document, IdP callbacks, `eu1`
   projects, and ids that name an unknown cell or none, which the platform
   answers with `421` or `404`.

Every path is matched at `/api/v1` and at the API's root alias. Before
forwarding, `X-Zitadel-Cell-Assertion`, `X-Zitadel-Cell-Vouch` and
`X-Zitadel-Invoked-By` are removed; the servers verify them anyway.

## Checks

`go test ./cmd/cloud-router` in `apps/api` checks that `urlmap.json` is
what `cells.json` generates, and routes every operation of the OpenAPI
document, with and without a project secret, against `api.SideOfPath` and
`api.SideOfRequest` (`internal/api/side.go`): a request side.go gives a cell
must reach the cell its id names, everything else the platform. It does so
for `cells.json` and for the same list with a second cell. Change a side in
side.go and the generator (`cmd/cloud-router/cells.go`) together.
