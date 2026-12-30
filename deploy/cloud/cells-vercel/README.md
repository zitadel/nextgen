# Cells trial on Vercel

The platform and two cells ([ADR 104](../../../docs/adrs/104-cells-ask-the-platform-who-is-calling.md)) on
Vercel, each server beside a PlanetScale Postgres of its own:

| Cell | Runs as | Vercel region | PlanetScale region |
| --- | --- | --- | --- |
| `eu1` | the platform's built-in cell | `fra1` | AWS `eu-central-1`, Frankfurt |
| `us1` | `cell` | `cle1` | AWS `us-east-2`, Ohio |
| `jp1` | `cell` | `hnd1` | AWS `ap-northeast-1`, Tokyo |

[`cells.json`](cells.json) lists them. [`render.mjs`](render.mjs) turns the
repository's `vercel.json` and [`urlmap.json`](urlmap.json) into the trial's,
and [`trial.mjs`](trial.mjs) runs it. The hosted cloud's project and databases
are not touched, and a push deploys nothing.

**A trial only.** All cells are services of one Vercel project, so Vercel hands
every server the variables of all cells. The launcher drops the other cells'
before the server starts. A production cell is a project of its own
(ADR 104 §9). Vercel's Services and Container Runtime are in beta.

## The databases

Create three PlanetScale Postgres databases, one per region above. In each,
create two roles under **Connect** and copy their URLs:

| URL | Port | Role inherits |
| --- | --- | --- |
| Pooled (PgBouncer) | 6432 | `pg_read_all_data`, `pg_write_all_data` |
| Direct | 5432 | `postgres` |

Both end in `/postgres?sslmode=verify-full&sslrootcert=system`.

## Run it

From a checkout of the branch to deploy, committed, after `pnpm install` and
`npx vercel@64.5.0 login`:

```sh
node deploy/cloud/cells-vercel/trial.mjs setup          # asks for the six URLs, creates the project
node deploy/cloud/cells-vercel/trial.mjs deploy         # migrates all three databases, seeds eu1
node deploy/cloud/cells-vercel/trial.mjs join us1 jp1   # adds the cells and deploys again
```

`setup us1` sets one cell's URLs again. The variables take effect at the next
`deploy`.

The console is at `/console/`. The root login is in
`~/.zitadel/cloud/cells-vercel/admin.json`, beside each cell's master key. Keep
that directory until the trial is deleted: without its key a database cannot be
read.

A join token lasts 15 minutes. If the deployment takes longer, the cell has to
be added again under a new id: change it in `cells.json`, regenerate the URL
map and run `setup` and `join` for it.

### The address

`join` and every client need the trial's address to be public. If a team's
default puts new projects behind Vercel Authentication, either add a custom
domain to the project before `deploy`, or open the project's `vercel.app`
address:

```sh
npx vercel@64.5.0 project protection disable cells-trial --sso --scope zitadel
```

The servers take their public address when they are deployed, so run `deploy`
again after a domain changes.

## Check it

```sh
curl https://ADDRESS/api/v1/platform/residencies                  # eu1, jp1, us1
curl -X POST "https://ADDRESS/api/v1/projects?residency=jp1" \
  -H 'content-type: application/json' -d '{"name":"Tokyo"}'       # proj_jp1_…
curl -o /dev/null -w '%{http_code}\n' https://ADDRESS/_cp/v1/x    # 404
```

The new project's row is in the Tokyo database only.

## Change the cells

Edit `cells.json`, then from `apps/api`:

```sh
go run ./cmd/cloud-router cells-urlmap ../../deploy/cloud/cells-vercel/cells.json
```

A Pro team can run functions in three regions.

## Take it down

Delete the `cells-trial` project on Vercel, the three databases on PlanetScale
and `~/.zitadel/cloud/cells-vercel`.
