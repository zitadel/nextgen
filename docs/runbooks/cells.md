# Running cells outside Vercel

[cloud.md](cloud.md) describes the hosted deployment, where the cloud
launcher (`apps/api/cmd/cloud-launcher`) turns Vercel's environment into
the server's and runs the control plane beside the lead region's cell. This
runbook describes the same deployment for an operator who runs the server
binary (`nextgen`) directly: on Kubernetes, Cloud Run, VMs or a laptop. The
design is in [ADR 097](../adrs/097-platform-and-projects-storage-and-trust.md),
[ADR 098](../adrs/098-cell-platform-credential-checks.md) and
[ADR 099](../adrs/099-platform-paths.md); the code is
`apps/api/internal/cell`, and its variables are in [Environment](#environment).

Most deployments need none of this. A single server with no `NEXTGEN_CELL*`
variable serves the platform and every project from one database, and that is
the shape most self-hosted installations run. Cells are an add-on for keeping
projects' end-user data in a chosen region. Platform data (accounts,
memberships, project names) lives in the control plane and is not covered by
a residency ([Data residency](../../apps/docs/content/docs/concepts/data-residency.mdx)).

## The processes

| Process | What it is | Its own database |
| --- | --- | --- |
| Control plane | `nextgen server` with `NEXTGEN_CELLS` set and no `NEXTGEN_CELL_ID`. Holds the platform (people, sessions, tokens, platform members and roles) and the project registry; places new projects in cells | the control plane's Postgres writer |
| Cell | `nextgen server` with `NEXTGEN_CELL_ID` set. Holds its projects' data; checks platform sign-ins and access against a read-only copy of the control plane's database | the cell's own Postgres, in its region |

One control plane, one or more cells. A cell's id is a residency code and a
number (`eu1`, `us1`, `eu2`): the residency a project is created in is read
off the code, so `eu1` and `eu2` both serve residency `eu`.

On Vercel the lead cell's process also runs the control plane (in-memory
hand-off, `NEXTGEN_PLATFORM_LEAD`), and the other regions answer platform
reads from their copy. Both are launcher features. Outside Vercel run the
control plane as its own server and leave `NEXTGEN_PLATFORM_LEAD` and
`NEXTGEN_PLATFORM_READS` unset: every platform request then goes to the
control plane.

The launcher also runs off Vercel, on a container platform (ECS, Cloud Run):
set `NEXTGEN_DEPLOYMENT_ENV` to `production` or `preview`, and it skips the
Vercel defaults: the server reads its container's limits, keeps its own
idle timeout, writes a request's audit event after the response, exports
logs over OTLP like spans and metrics when an endpoint is set, and sends
nothing to Vercel's Datadog intake for `DD_API_KEY` (point
`OTEL_EXPORTER_OTLP_ENDPOINT` at the Datadog agent instead). No cron job
calls it there, so without `CRON_SECRET` the server drains its background
jobs and purges expired audit events itself; with it, something must call
`/cron/jobs` and `/cron/events-retention` (and each under `/<cell>/`) with
the secret as bearer token, as `vercel.json` schedules them. It mints its own
request IDs, migrates production from whatever image runs it (the check
that production deploys from its branch is Vercel's), and serves the
console only when the image embeds it (`build-launcher.sh` builds without;
`NEXTGEN_SERVER_CONSOLE_ENABLED` overrides). Its lead and regional platform
reads need an image built for one cell (`NEXTGEN_CELL` at build, as
`build-launcher.sh` stamps it). An image that learns its cell from
`NEXTGEN_CELL_ID` at runtime serves that cell only, like the bare server
above.

The Go server is the whole API, but not the whole hosted cloud: the bot
check (BotID) in front of the sign-in widget's calls, the billing and CRM
workflows (Workflow SDK) and the hourly usage report live in
`apps/cloud-functions`, which runs only on Vercel. When the API moves to
AWS, keep that app on Vercel with `CLOUD_ZITADEL_URL` naming the API, or
replace those parts; without that app none of them runs.

## Environment

Every server reads its database and master key as a single server does
([configuration](../quick-start/configuration.md)). For a deployment people
can sign in to, every server, the control plane and each cell, also needs:

| Variable | Why |
| --- | --- |
| a master key | `server.master_keys` in the config file (`--config`), or a key file in `<server.data_dir>/master-keys/`; no environment variable sets it ([Encryption keys](../quick-start/configuration.md#encryption-keys)). Set `NEXTGEN_SERVER_GENERATE_MASTER_KEY=false`, so a server without one fails instead of minting one in its container (`nextgen seed` never mints one) |
| `NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=true` | the platform project people sign in to. A cell checks personal access tokens and the platform's access tokens only with it |
| `NEXTGEN_SERVER_PUBLIC_BASE` | the edge's origin, `https://auth.example.com`, the same on every server: the platform's issuer is derived from it, and a cell checks access tokens against that issuer |
| `NEXTGEN_OAUTH_ENABLED=true` | the platform's OAuth issuer, which the CLI and MCP clients sign in with; a cell needs it to check the access tokens it signs |
| `NEXTGEN_PERSONAL_ACCESS_TOKENS_ENABLED=true` | only where people use personal access tokens |
| `NEXTGEN_SERVER_TRUSTED_PROXY_HOPS` | how many `X-Forwarded-For` entries the proxies in front append ([Edge routing](#edge-routing)) |

The control plane also takes `NEXTGEN_PLATFORM_OPERATORS`, the user ids
that administer every project, which its seeding grants. The cell layer adds:

| Variable | Control plane | Cell |
| --- | --- | --- |
| `NEXTGEN_CELL_ID` | unset | the cell's id, `eu1` |
| `NEXTGEN_CELLS` | the cells new projects may go to, `eu1,us1`. Setting it makes the server the control plane | unset |
| `NEXTGEN_CELL_HOP_SECRET` | the hop secret | the same secret |
| `NEXTGEN_CELL_DIRECTORY_DSN` | the control plane's own database (registry, heartbeat, epoch) | the cell's own database (queue of audit events for the control plane) |
| `NEXTGEN_CELL_PLATFORM_DSN` | unset | the control plane's database, read-only copy in the cell's region, as the reader role below |
| `NEXTGEN_CELL_PLATFORM_PRIMARY_DSN` | unset | the control plane's writer, as the reader role below |
| `NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER` | unset | how stale the copy may be, with the writer unreachable, before platform credentials fail closed; a Go duration, default `120s` |
| `NEXTGEN_CELL_BASE` | the origin servers reach each other at, `https://auth.example.com` | the same |
| `NEXTGEN_CELL_BASES` | optional: a server's direct origin, `cp=http://cp.internal:8080,eu1=http://eu1.internal:8080` | the same |
| `NEXTGEN_REGION` | where it runs, for `X-Zitadel-Served-Region` and spans; default `VERCEL_REGION`, else `AWS_REGION` | the same |
| `NEXTGEN_POSTGRES_TRANSACTION_REPLAY` | `on` when the writer can move between regions (Aurora Global Database) | the same |

- **The hop secret** signs what servers believe of each other: a request one
  server relays to another, the caller's host and address on it, a person
  the control plane names to a cell, a signed create and a claim. Give every
  server the same random value (32 bytes or more). A server without it logs
  `no hop secret` at start and believes no relay.
- **`NEXTGEN_CELL_BASE`** is where a server sends a request for another:
  `Base + "/" + id`, which the edge routes (below). With `NEXTGEN_CELL_BASES`
  a server goes straight to the origin named there instead, which skips the
  edge on an internal network. A server with neither (and not on Vercel,
  where `VERCEL_URL` is the base) logs `no NEXTGEN_CELL_BASE or
  NEXTGEN_CELL_BASES` at start and answers every relay 502.
- `NEXTGEN_CELL_BYPASS` is Vercel's deployment-protection bypass; leave it
  unset elsewhere.
- `NEXTGEN_CELL_HOP_KEY` lets a cell hold only its own derived key instead of
  the secret. It is raw bytes, which an environment variable carries badly,
  and a cell without the secret cannot sign a relay to another cell, so this
  runbook does not use it.

## Databases

> [!NOTE]
> Decided on 2026-12-14 (ADR 098, D97): cells will ask the control plane
> over HTTP and need no copy of its database and no login on it. This
> section describes the code as it runs today, on the copy.

- **The control plane** needs its writer and, in each cell's region, a
  read-only copy (an Aurora Global Database secondary, or a Postgres
  streaming replica). In the writer's own region the copy is the cluster's
  reader endpoint.
- **A reader role** for the cells, on the control plane's cluster:

  ```sql
  CREATE ROLE cell_reader LOGIN PASSWORD '...';
  GRANT pg_read_all_data TO cell_reader;
  ```

  `pg_read_all_data` covers every database and schema of the cluster, so a
  new database (a preview's) needs no grant. Use it in both
  `NEXTGEN_CELL_PLATFORM_DSN` and `NEXTGEN_CELL_PLATFORM_PRIMARY_DSN`. The
  writer DSN must name the role too: a cell never writes the control plane's
  database.
- **The heartbeat.** The control plane writes a row every second, through
  `pg_cron` where the database has it (Aurora: in `cron.database_name`),
  else from the server. A cell reads the copy's lag from it: more than 5 s
  behind, it asks the writer; writer unreachable and copy older than
  `NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER`, platform sign-ins fail with 503
  (`cell.session_unavailable`). A lag the cell cannot read (no beat) never
  fails closed. With `pg_cron` the lag is the copy's age of the row by its
  own clock, so clock skew between the clusters shifts it one to one.
  Without it, the lag is the writer's row as last probed (every 5 s) minus
  the copy's, understated by the probe's age: the 5 s switch acts at 5 to
  10 s of real lag.
- **Each cell** has its own Postgres in its region, with the same two roles a
  single server uses (one that migrates, one that serves).
- **Pool sizes.** A cell's pools on the control plane's databases are sized
  for one Vercel function instance: 2 connections for sign-in checks, 1 for
  placements and probes, and 2 on `NEXTGEN_CELL_DIRECTORY_DSN`. A long-lived
  server takes all its requests through them, so give each DSN a
  `pool_max_conns` (`?pool_max_conns=10`) that fits its load and the
  cluster's `max_connections`.

## Start and migrate order

1. Migrate the control plane: `nextgen migrate` with the control plane's
   environment. Besides the server's tables it makes the registry and the
   heartbeat. Run it before any new control plane serves.
2. Seed it: `nextgen seed --config <file>`, with `--user-file` for the
   bootstrap admin, whom `NEXTGEN_PLATFORM_OPERATORS` names. It creates the
   platform project and the admin, and changes nothing on a second run.
3. Migrate each cell: `nextgen migrate` with the cell's environment. It makes
   the cell's tables and its event queue in its own database. Then seed it
   with its environment and no `--user-file`: a server with
   `NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT` that starts with `--seed=false`
   does not start where its database has no platform project. The platform's
   people, sessions and tokens stay in the control plane.
4. Start the control plane, then the cells: `nextgen server --seed=false`.
   A cell started first serves its projects, but platform calls through it
   fail until the control plane is up. A cell whose own database is down
   still starts: it relays what is the control plane's or another cell's,
   answers its own projects 503 (`cell.starting`) and connects again with
   backoff, up to every 30 s. Each try that fails logs `this cell did not
   start; trying again` (the control plane beside the lead: `the control
   plane beside this cell did not start`) at ERROR. A configuration error
   is retried the same way and never ends the process: alert on the line.
5. Wait for the control plane's copy to reach each region before sending
   traffic there; until it does, the cell asks the writer for every miss.

A new version follows the same order: control plane first, then the cells.

## Edge routing

Put one origin (the `NEXTGEN_CELL_BASE`) in front of every server, with
these rules in order:

| Path | Goes to |
| --- | --- |
| `/<cell>/...` (`/eu1/...`, `/us1/...`) | that cell. The cell strips the prefix |
| `/cp/...` | the control plane. It strips the prefix |
| everything else the server serves (`/api/...`, `/oauth/...`, `/.well-known/...`, the console at `/ui/console/...` (`/console/...` under the launcher), the IdP callbacks, `/livez`, `/readyz`) | the nearest cell |

The entry cell routes the rest itself: a project's request goes to the
project's cell (read from the registry on its copy), a platform request or
a project create to the control plane, each relayed at most once with the
hop secret. So the
edge needs no rule per project, and a cell in any region can be the entry.
What names no project, the console's assets included, is relayed to the
control plane; an edge rule that sends `/ui/console/...` straight to the
control plane saves that hop per asset.

- Keep the `Host` and `Origin` headers as the browser sent them, and pass the
  client address in `X-Forwarded-For`. A cookie request whose origin is not
  the host it reached is refused (`cell.origin`).
- Set `NEXTGEN_SERVER_TRUSTED_PROXY_HOPS` on every server to the number of
  `X-Forwarded-For` entries the proxies in front append, counted from the
  right: `1` behind an AWS ALB, `2` with CloudFront in front of it. The
  default, `0`, takes the first entry, which is right only behind an edge
  that overwrites the header (Vercel); behind one that appends, the caller
  chooses the address that rate limits and audit events record, and that a
  relay signs onward.
- A CDN in front (CloudFront) may cache only what a project's edge cache
  policy allows: an answer it keeps out of shared caches says
  `Cache-Control: private` (`private, no-store` where the server set none)
  and `CDN-Cache-Control: no-store`. Give the CDN a cache policy that
  honours the origin's `Cache-Control`.
- The edge needs no rule for the `zitadel_fresh` cookie: on Vercel the cell
  reads it to send a browser's reads to the lead for 5 s after it wrote. With
  the control plane as its own server every platform read goes to it
  anyway.
- `/livez` and `/readyz` are answered by the server that receives them, so a
  load balancer's health check on a cell sees that cell, also while the
  control plane is down. While a cell starts, `/livez` answers 200 and
  `/readyz` 503, both at once.
- Send no request to `/<cell>/...` from outside unless you mean that cell:
  a cell answers what it is sent by name and does not route it further.

## Checking by hand

Every answer says where it was served:

```sh
curl -si https://auth.example.com/api/v1/platform/residencies | grep -i '^x-zitadel'
curl -si -H "Authorization: Bearer $TOKEN" \
  https://auth.example.com/api/v1/projects/$PROJECT_ID | grep -i '^x-zitadel'
```

| Header | Says |
| --- | --- |
| `X-Zitadel-Served-Cell` | the cell that answered |
| `X-Zitadel-Served-Region` | its `NEXTGEN_REGION` (`VERCEL_REGION` on Vercel, `AWS_REGION` on ECS) |
| `X-Zitadel-Cell-Route` | how it got there: `edge` (the edge sent it) or `relay` (another server did) |
| `X-Zitadel-Hop-Ms` | the time a relay took, on the relaying server's answer |
| `X-Zitadel-Control-Plane-Region` | set when the control plane answered |
| `X-Zitadel-Platform-Read` | a region answered a platform read from its copy (launcher only) |
| `X-Zitadel-Jurisdiction` | the project's jurisdiction, on an answer an edge cache may keep |

What to expect: residencies come from the control plane
(`X-Zitadel-Control-Plane-Region`); a project in `eu1` reached through a US
edge says `Served-Cell: eu1`, `Cell-Route: relay` and a `Hop-Ms` near the
round trip between the regions; through an EU edge, `Cell-Route: edge`.

## Errors

A caller sees one of the API's own codes, with what happened between the
servers in `details.reason`. A 502 and every 503 but `cell.not_provisioned`
carry `Retry-After`. The TypeScript clients (`@zitadel/api`, the console,
the CLI) send a `GET` or `HEAD` once more after a 429, 502 or 503 whose
`Retry-After` is 5 s or less, and never a write; the Go client never
retries, and hands the caller the status and its `RetryAfter`.

| `details.reason` | Status, code | Means | Do |
| --- | --- | --- | --- |
| `cell.starting` | 503 `unavailable` | the cell that holds the project is starting; a request waits up to 10 s for it first | wait; if it stays, the cell cannot reach its own database |
| `cell.platform_unavailable` | 503 `unavailable` | the control plane beside the lead's cell is starting (launcher) | wait; if it stays, the control plane cannot reach its database |
| `cell.platform_elsewhere` | 503 `unavailable` | a platform request reached a server that runs no control plane and has no lead to send it to | check the edge's `/cp/` rule and `NEXTGEN_CELL_BASE(S)` |
| `cell.platform_loop` | 508 `unavailable` | a platform request crossed the edge twice: the lead runs no control plane | unset `NEXTGEN_PLATFORM_LEAD`, or point it at the cell whose process runs the control plane |
| `cell.directory_unavailable` | 503 `unavailable` | no server could say which cell holds the project: the control plane could not read its registry, or a cell could read neither the copy nor the writer of the control plane's database for a project it had not placed before and does not hold itself (`Retry-After: 5`, the time the cell keeps that answer) | on the control plane, `NEXTGEN_CELL_DIRECTORY_DSN`; on a cell, its `NEXTGEN_CELL_PLATFORM_DSN` / `_PRIMARY_DSN` |
| `cell.session_unavailable` | 503 `unavailable` | a cell could check a session against neither the copy nor the writer | the cell's `NEXTGEN_CELL_PLATFORM_DSN` / `_PRIMARY_DSN`, the copy's lag |
| `cell.hop_unavailable` | 503 `unavailable` | the control plane could not name the person to the cell or sign the hop, or a cell could not verify a hop: signed with another hop secret, or older than its 30 s | the control plane's database; the same `NEXTGEN_CELL_HOP_SECRET` on every server (change it on all at once); clocks in sync |
| `cell.forward_failed` | 502 `unavailable` | a relay got no answer: from the project's cell within 25 s, or from the control plane within 5 min | that server's health, and the base the relay used (`NEXTGEN_CELL_BASE(S)`) |
| `cell.not_provisioned` | 503 `unavailable` | a cell with no databases and not in `NEXTGEN_CELLS` (launcher) | finish setting the cell up, or remove its route |
| `cell.session`, `cell.unauthenticated` | 401 `auth.unauthorized` | the credential signs no one in any more | none: the client signs in again |
| `cell.authorization` | 400 `req.invalid` | the request carried more than one `Authorization` header | a proxy in front that adds one |
| `cell.path` | 400 `req.invalid` | the path after a prefix started with `//` | none |
| `cell.unknown` | 400 `req.invalid` | a create named a cell the control plane does not know | add it to `NEXTGEN_CELLS`, or name a residency |
| `cell.body_too_large` | 413 `req.invalid` | a body over 4 MiB on a request a server reads before it serves or relays it | none |
| `cell.origin` | 403 `auth.csrf_invalid` | a cookie request came from another origin | the edge must keep `Host` and `Origin` |
| `cell.create_forbidden` | 403 `proj.cell_forbidden` | a create was sent to a cell by its prefix (`/<cell>/api/v1/projects`) without the control plane's signature | send creates to the plain path; the entry cell relays them to the control plane |
| `cell.not_forwarded` | 403 `auth.scope_insufficient` | the control plane was asked for a project in a cell with a credential that is not a person's and not that project's secret (a team key, a token short of a scope) | none: a person's session or token makes this call |
| `cell.hop_project`, `cell.hop_request` | 403 `auth.scope_insufficient` | a hop was used for another project or request | something between the servers rewrote the path, query or body; otherwise a replay attempt |

The claim, events and abandon answers (`/.well-known/zitadel/cell/...`)
pass only between servers; their codes are in the asking server's log.

## Adding a cell

1. Create the cell's database in its region and the control plane's copy
   there; grant `cell_reader` if the copy is a new cluster.
2. Start the new server with `NEXTGEN_CELL_ID=<id>` and the environment
   above; migrate it first.
3. Add the edge rule `/<id>/...` and, if the region gets its own entry, the
   geographic rule for the rest.
4. Add the id to the control plane's `NEXTGEN_CELLS` and restart the control
   plane. From then on new projects of its residency may go there; a new
   residency code (`ap1`) also appears in `GET /api/v1/platform/residencies`.
   Existing projects stay where they are: there is no move.

Remove a cell in the opposite order, and only once it holds no project:
take it out of `NEXTGEN_CELLS` first, so nothing new is placed there.
