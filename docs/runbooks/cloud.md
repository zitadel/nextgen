# Hosted cloud runbook

**`preview.zitadel.com` is production.** Vercel deploys `main` to the
`zitadel/cloud` project. The build changes the database **before** traffic
moves. [Instant Rollback](#deploying) leaves those changes in place.

| Task | Start here |
| --- | --- |
| Develop or verify | [Run locally](#running-the-cloud-locally) · [Check a deployment](#checking-a-deployment-by-hand) |
| Ship or roll back | [Deploy](#deploying) · [Failed checks](#deployment-checks) · [Caches](#build-caches) |
| Investigate an incident | [Request errors](#request-errors) · [Sign-in](#sign-in-and-onboarding) · [Scheduled jobs](#scheduled-jobs) · [Axiom](#observability-and-alerting) |
| Manage data and access | [Preview cleanup](#preview-cleanup) · [Rotate keys](#rotating-the-master-key) · [Restore](#backups-and-restore) · [Accounts](accounts.md) |
| Configure the project | [Setup](#one-time-setup) · [Domains](#layout) · [Schemas](#built-in-schemas) · [Go imports](#go-import-path) |

## Layout

See the [service and route map](../design/cloud/architecture.md#routing),
[build tasks](../../apps/cloud/README.md) and [Vercel config](../../vercel.json).
The Go server and the `jobs` daemon run from one
[image](../../apps/api/cmd/cloud-launcher/Dockerfile) with different arguments.
Keep both in `fra1` beside Postgres. The server's region override must match
its Dockerfile path exactly or Vercel uses the project regions.
`nextgen-preview-cloud.vercel.app` and `nextgen-docs-zitadel.vercel.app`
redirect to production.

The [launcher](../../apps/api/cmd/cloud-launcher/main.go) derives the public
base from `VERCEL_PROJECT_PRODUCTION_URL` in production or `VERCEL_BRANCH_URL`
in previews, falling back to `VERCEL_URL`. This sets the platform project's
primary origin, issuer and console links. Vercel picks the shortest production
domain, and a customer's counts. **Before adding a shorter domain or a
customer's**, set `NEXTGEN_SERVER_PUBLIC_BASE=https://preview.zitadel.com` in
Production and redeploy. With `NEXTGEN_DOMAINS_HOSTED_LOGIN=true` a production
build without it fails. Next.js builds the share images' URLs of the website
and the docs from the same variable, so give both a `metadataBase` first as
well. The launcher adds the deployment's own `vercel.app` URLs to any custom
`NEXTGEN_SERVER_CONSOLE_ORIGINS`.

## Running the cloud locally

From the repository root with workspace dependencies installed, run
`pnpm run cloud`. Open [the console](http://localhost:3000/console/) with
`.zitadel/local/cloud/admin.json`. The local master key and SQLite data
persist in that directory. Removing it resets the local environment.

[run-cloud.mjs](../../scripts/run-cloud.mjs) starts `vercel dev -L` without
a Vercel login. It compiles the Go server from source instead of building
its image, so it needs no Docker, and leaves out the daemon. Leave
`CLOUD_DATABASE_URL` unset for SQLite. The launcher migrates and seeds at
startup locally. Set `CLOUD_DEV_PORT` to move the
port or `CLOUD_DEV_DEBUG=1` to diagnose startup and check the project root
in a worktree.

- The console serves a build with the cloud add-on. For live edits use
  [the add-on's dev commands](../../apps/cloud-console/AGENTS.md). Keep
  `assets/` out of the SPA fallback or local scripts receive HTML.
- `CLOUD_URL=http://localhost:3000 pnpm check:cloud` has known differences.
  Local redirects lose the query (open `/console/claim?…` directly),
  `next dev` omits immutable caching and `vercel dev` replaces schema headers.

## Deploying

| Git branch | Deployment |
| --- | --- |
| `main` | Production on every push. Release tags and npm packages serve self-hosted installs |
| `changeset-release/*`, `dependabot/**`, `gh-readonly-queue/**` | Disabled by `git.deploymentEnabled` in [vercel.json](../../vercel.json). Push a dependency bump to your own branch to preview it |
| Other branches | Preview with a [branch database](#database), including docs-only changes |

**Use expand/contract for migrations and platform defaults.** The previous
deployment serves the new schema and defaults until the domains move. A
failed build, a blocked promotion or Instant Rollback can leave the previous
binary serving those changes. Ship a corrected default if needed. An older
seed won't replace a newer release.

The `database` service's build runs the first two steps. Its function
serves nothing and no route reaches it. Vercel builds the services in
parallel, and one that fails stops the deployment.

1. The launcher checks the serving configuration and production branch
   before migrating. Migrations use the direct connection.
2. [Seed](../../apps/api/cmd/server/seed.go) uses the pooled connection
   under a direct session lock. It deploys the platform project and public
   origin, imports missing bootstrap users and reconciles the platform admins.
   Check the build log for both steps. Seed exports no telemetry.
3. The container starts with `--seed=false`. For `the platform project does
   not exist` or a `platform project:` error, check the database and public
   base, then redeploy the current commit to seed again.

**To go back**, use Instant Rollback, then revert the commit on `main`. A
rollback to a deployment from before the container runtime serves from the Go
function again, on the same database. Stop the daemon
[separately](#scheduled-jobs).

For `vercel deploy`, pass
`--build-env VERCEL_GIT_COMMIT_REF=<branch> --build-env VERCEL_GIT_COMMIT_SHA=<sha>`.
The branch selects the preview database. Production builds, including
promotions, require the ref to match `CLOUD_PRODUCTION_BRANCH` (default `main`).

To test a branch **against production data**, change Vercel's Production →
Branch Tracking and Production's `CLOUD_PRODUCTION_BRANCH` together. Push a
file change (empty commits can be skipped). Every push now runs production
migrations. Use only migrations that will land unchanged. Restore tracking
to `main` and remove the override afterward.

### Migrations

`node scripts/check-migrations.mjs --base <commit>` checks a change. CI runs
it on every pull request and merge group.

- **Never edit a migration that is on `main`.** Production never runs it
  again. Add a new one, numbered after every one on `main`.
- **Expand, then contract.** Add tables, indexes and columns that are nullable
  or have a constant default. Dropping, renaming, retyping or emptying what
  the server reads, or adding a `NOT NULL` column it doesn't write, is a
  contract step. Ship it once production runs code that no longer uses the old
  shape, and name that code's commit on `main` in the file:
  `-- contract: unused since <commit> <why>`. After it, Instant Rollback to a
  deployment that still uses the old shape no longer works.
- **Locks aren't checked.** The tables are small. Once one is big enough that
  a lock is felt, set a `lock_timeout`, build indexes `CONCURRENTLY` and add
  constraints `NOT VALID`.

## Deployment checks

[GitHub Actions](../../.github/workflows/deployment-checks.yml) tests the
deployment's own URL. The [shared workflow](../../.github/workflows/deployment-suite.yml)
runs docs, signed-out console and schema checks. Previews also run the packed
CLI through project creation, deployment, rollback and claim.

| Target | Trigger | Result |
| --- | --- | --- |
| Preview | `deployment_status` on the deployed commit | PR checks for each suite |
| Production | [production-checks.yml](../../.github/workflows/production-checks.yml) on `vercel.deployment.ready` | Workflow from `main`, tests and statuses on the deployed SHA |

To gate production domains, add `docs (Production)`, `console (Production)`
and `schemas (Production)` under Vercel → Build & Deployment → Deployment
Checks. Otherwise a failed check won't block traffic. Force Promote bypasses
the gate. Only use checks triggered before domain assignment, since Vercel
emits `deployment_status` afterward.

**On failure**, read the annotation for the contract and URL, then the run
summary for the commit and reproduction command. Browser failures have
screenshot artifacts. Rerun a flaky production check from its original run
to update the same commit. For an independent check use
`gh workflow run deployment-checks.yml --ref <branch> -f url=<deployment-url>`.
This won't update production statuses. Add `-f cli=true` only for previews.

**Protection.** Run `gh secret set VERCEL_AUTOMATION_BYPASS_SECRET --repo zitadel/nextgen`
and paste the project's Protection Bypass for Automation value at the prompt.
Repeat after rotation. The [CLI proxy](../../e2e/cli/support/bypass-proxy.ts)
adds the header for the CLI.

Artifacts are public. Upload only screenshots of pages free of secrets.
Traces, HTML reports and error contexts can expose headers. Register tokens
minted during a run with `::add-mask::` before logging.

### Checking a deployment by hand

Run from the deployed commit. Install Chromium once with
`corepack pnpm --filter @zitadel/e2e exec playwright install chromium`.

**The CLI suite leaves a project behind.** It [skips only the public
production origin](../../e2e/cli/support/cli.ts). For protected URLs,
export `VERCEL_AUTOMATION_BYPASS_SECRET` from the project's automation settings.
Verify the target in Vercel and choose one command.

| Target | Command |
| --- | --- |
| Public production domain | `CLOUD_URL=https://preview.zitadel.com pnpm check:cloud` |
| Protected production deployment | `CLOUD_URL="$DEPLOYMENT_URL" pnpm exec turbo run e2e-deployment console-deployment schemas-deployment --continue` |
| Protected branch preview only | `CLOUD_URL="$PREVIEW_URL" pnpm check:cloud` |

Use `--filter=@zitadel/docs` for docs alone. The workflow summary gives
the single-suite command for each check.

### Build caches

- **Turbo.** Check `cache hit` or `cache miss` in the build log and the Run
  Summary for the cause. Under [Vercel's cache policy](https://vercel.com/docs/monorepos/remote-caching#how-cache-policies-isolate-artifacts),
  a preview reads its branch and `main` and writes only to its branch.
  Next.js builds include the deployment ID for Skew
  Protection. The [launcher tasks](../../apps/cloud/turbo.json) always run.
  For a suspect entry redeploy without the build cache to skip both caches.
  A team owner can clear Remote Caching in Build and Deployment settings.
- **Vercel.** Production saves `node_modules`, Next.js and Go caches.
  Previews restore production's archive and skip upload. Check the final
  production log for `Uploading build cache`, then `Restored build cache`
  on the next build. A successful deploy can still exceed the 5 GB limit.
  Check [install:cloud](../../package.json) for stale packages and
  [build-launcher.sh](../../apps/cloud/build-launcher.sh) for Go cache pruning.
  `vercel redeploy` skips both caches by default.

## Database

PlanetScale org `zitadel` has separate `production` and `preview` Postgres
clusters in AWS `eu-central-1`. Configure both URLs per Vercel environment
from PlanetScale Connect, using `/postgres?sslmode=verify-full&sslrootcert=system`
without pool parameters.

| Sensitive variable | Connection | Production role | Preview role |
| --- | --- | --- | --- |
| `CLOUD_DATABASE_URL` | PgBouncer 6432 for serving and seeding | Server | Preview migrator |
| `CLOUD_MIGRATOR_DATABASE_URL` | Direct 5432 for migrations and session locks; the launcher unsets it before the server or the daemon starts | Migrator | Preview migrator |

The [launcher](../../apps/api/cmd/cloud-launcher/database.go) substitutes a
`preview_<branch>_<hash>` database in both preview URLs. It stamps the database
comment with the branch and deployment time. Pushes reuse the database.
On certain migration conflicts after renumbering, the launcher recreates
the preview database empty and retries once. Production never takes that path.

### Preview cleanup

[preview-cleanup.yml](../../.github/workflows/preview-cleanup.yml) drops a
same-repository branch's database when its PR closes. Fork and Dependabot
runs skip cleanup. A daily sweep drops databases idle for **3 days** without
an open PR or **30 days** even with one. Missing timestamps and stamps that
change during the sweep are skipped. Deployments stay up without their
database until a new build recreates it empty.

- Set `CLOUD_PREVIEW_MIGRATOR_DATABASE_URL` in GitHub to the **Preview**
  direct URL above. PlanetScale calls the preview cluster's `main` a production
  branch. Verify the cluster. The launcher refuses a base database holding
  the server schema. For additional cells, set
  `CLOUD_PREVIEW_EU1_MIGRATOR_DATABASE_URL` or `CLOUD_PREVIEW_US1_MIGRATOR_DATABASE_URL`
  only where applicable.
- In Actions, run **preview-cleanup** manually to list candidates. Tick
  **Drop** only after checking the list. For one branch, build the launcher
  with `sh apps/cloud/build-launcher.sh`. Export `CLOUD_MIGRATOR_DATABASE_URL`
  with the Preview direct URL, set `BRANCH` to the Git branch and run
  `apps/cloud/dist/nextgen-launcher drop-preview --dry-run -- "$BRANCH"`.
  Verify the target, then omit `--dry-run` to delete it.
- For `owned by … which neither … nor postgres inherits`, open PlanetScale →
  Settings → Roles → **Reassign objects** on the old build role and transfer
  its preview databases to `postgres`. Both build and cleanup roles must
  inherit `postgres`.

## One-time setup

### 1. PlanetScale

Create the [two clusters](#database) on separate infrastructure. Use high
availability for production once customers depend on it.

- On `production/main`, give the server role `pg_read_all_data` and
  `pg_write_all_data`. Give the migration role `postgres` for extensions,
  schema ownership and database options.
- On single-node `preview/main`, give `vercel-preview-migrator` the
  `postgres` role. The launcher creates databases as `postgres` so
  [cleanup](#preview-cleanup) can drop them.

### 2. Master keys and root admins

**For new environments only.** Keep production and preview keys and logins
separate. Branch code runs with preview secrets. For an existing environment
follow [key rotation](#rotating-the-master-key).

With Node, `jq` and Vercel access to `zitadel/cloud`, run from the repo root.

```sh
corepack pnpm install --frozen-lockfile
sh apps/cloud/setup-secrets.sh --email admin@zitadel.com production preview
```

[setup-secrets.sh](../../apps/cloud/setup-secrets.sh) writes owner-only files
under `~/.zitadel/cloud/<environment>/` and sets three Vercel variables per
target. Keep the local files together for rotation.

| Variable | Local source |
| --- | --- |
| `MASTER_KEY_PEM_B64` (sensitive) | `master-key.b64`, the base64 AES-256 JWK from `master-key.jwk` |
| `MASTER_KEY_ID` | `master-key.id`, normally `cloud-<environment>-<year>-<month>` |
| `BOOTSTRAP_ADMIN_USER_JSON_B64` (sensitive) | `admin-user.b64`, the [bootstrap document](../../apps/cloud/admin-document.mjs) with the password hash |

With `op` and `OP_VAULT` set, the script stores the key and login in
1Password. Otherwise store `master-key.jwk` and the login in `admin.json`
there by hand. Keep an offline key copy for [restores](#backups-and-restore).

**Root access.** The launcher defaults `NEXTGEN_PLATFORM_ROOT_USER_ID` to
the document's required `header.id` (`user_platformadmin`). The account
administers every project. Use its 1Password login at `/console/` only for
recovery. All new preview databases share the preview login.

[Seed skips existing users](../../apps/api/internal/bootstrap/users/import.go).
`--new-admin` prepares a fresh database only. Neither replacing the document
nor using the console or API resets an existing root password.
[ADR 098](../adrs/098-root-account-and-platform-admins.md) describes the planned
reset command. For additional admins set `NEXTGEN_PLATFORM_OPERATORS` to
comma-separated platform user IDs and redeploy. Seed reconciles grants made
through configuration and always includes root.

### 3. Vercel project

Use the repository root, Node.js 24 and production branch `main`. Enable
previews, Web Analytics, Speed Insights, Cron Jobs and automatic exposure of
System Environment Variables. The Workflow SDK needs `VERCEL_DEPLOYMENT_ID`
and seed needs the [public base](#layout). Keep Vercel Authentication on
and configure [Protection Bypass for Automation](#deployment-checks) for
checks and calls from preview functions to their own server.

Set the [database URLs](#database) and [bootstrap variables](#2-master-keys-and-root-admins)
separately for Production and Preview. Pipe sensitive values into
`vercel env add NAME production --sensitive --yes` or its `preview` equivalent.
Review any `NEXTGEN_*` overrides before redeploying.

| Variable | Target and value |
| --- | --- |
| `CRON_SECRET` (sensitive) | Required for both builds. Generate a separate `openssl rand -hex 32` value per environment, store in 1Password and use for [scheduled jobs](#scheduled-jobs) |
| `CONSOLE_SPEED_INSIGHTS_SAMPLE_RATE`, `DOCS_SPEED_INSIGHTS_SAMPLE_RATE`, `WEBSITE_SPEED_INSIGHTS_SAMPLE_RATE` | Both, `0.01` for 1% of page loads. Unset samples all, `0` disables. Redeploy after changes |
| `ENABLE_EXPERIMENTAL_COREPACK`, `TURBO_TELEMETRY_DISABLED`, `TURBO_PLATFORM_ENV_DISABLED` | Both, `1` for pinned pnpm, no Turbo telemetry and no warnings about intentionally hidden variables |
| `VERCEL_FORCE_NO_BUILD_CACHE_UPLOAD` | Preview only, `1` to skip upload. Leave `VERCEL_FORCE_NO_BUILD_CACHE` unset so restores work |

Configure [telemetry](#observability-and-alerting) separately. Stripe and
HubSpot need no credentials while their adapters are mocks.

### 4. Firewall rules

[Vercel Firewall](../adrs/078-abuse-prevention-in-layers.md) rules apply
across deployments. Check the current action with
`vercel firewall rules list --project cloud --scope zitadel`. Each fixed
window is 60 seconds per address.

| Rule | Match | Limit |
| --- | --- | ---: |
| `server-per-address` | Every server path, including legacy roots | 3000 |
| `credential-free-operations` | `createProject` and `getProjectClaimWindow` with and without the API prefix | 30 |
| `cloud-account-ensure` | `POST /cloud/api/account/ensure` | 20 |
| `telemetry-proxy` | `/telemetry/mixpanel/*` | 300 |

Start with `log` (no blocking). Check a week of traffic for legitimate
clients near the limit, especially shared CI and relay IPs. Update
`server-per-address` whenever a server route outside `/api/` changes.
Keep browser challenges off SDK and CLI paths. Set `RULE` to the name above.

```sh
vercel firewall traffic list --action log --dimension rule --dimension ip --project cloud --scope zitadel
vercel firewall rules update "$RULE" --rate-limit-action rate_limit --project cloud --scope zitadel
vercel firewall diff --project cloud --scope zitadel
```

Review the whole diff. `vercel firewall publish --project cloud --scope zitadel`
activates **all** staged changes. `discard` drops the draft.

## Operating

### Request errors

1. Look up `X-Request-Id` from the response or error page. Strip `req_` to
   search Vercel. On a protected preview the response's `x-vercel-id` can
   refer to an outer hop.
2. Search by HTTP status, then by request ID. Vercel tags Go output as
   `info`, even on crashes. With Vercel CLI 64 or newer, use the following
   queries and set `REQUEST_ID` to the ID from step 1.

   ```sh
   vercel logs requests --scope zitadel --project cloud --environment production --since 24h --query 'httpStatus>=500'
   vercel logs --scope zitadel --project cloud --since 24h --query "requestId:\"$REQUEST_ID\""
   ```

3. Read the server JSON `level`, trace ID, `error.stackTrace` and `version`
   in the [Axiom](#observability-and-alerting) `vercel` dataset. Group errors
   by message and stack. For a startup 500 check the launcher's database host,
   database name and final error.

| Symptom | What to check |
| --- | --- |
| 502 on a POST | Vercel's proxy sent it on a connection the server was closing. Keep `server.idle_timeout` at `0` |
| `content security policy violation` | Read the page, directive and blocked source from `/csp-report` logs. Check [page hashes and 404s](../design/cloud/csp-docs-and-website.md) |
| `failed to flush request audit event batch` | `dropped` of the `batch_size` events were lost. Check `first_error`. The warnings `written by an attempt that reported a failure` and `retried one at a time` mean that none was |
| Slow requests | Subtract handler duration from the request log time. Compare with the Unix milliseconds in the Vercel ID. A gap of 0.5–2 s suggests a new container. Long handler times can mean CPU or pool contention |

Each instance shares one vCPU and four pooled connections across concurrent
requests. The fifth database user waits. PgBouncer pools by database and
role, so every active preview adds a pool. Check cluster `max_connections`
before increasing pool size. Raising the cluster limit requires a restart.
Audit events are written up to two seconds after the response. A container
keeps running between requests, and Vercel sends it SIGTERM and waits 30
seconds before it stops it. The server uses that time to finish its requests
and write the events and telemetry it still holds. Look for `server shut down`.
Vercel stops a container after 5 idle minutes in production and 30 seconds in
previews.

Check `Go memory limit set` for the password hashing budget. The launcher
defaults `GOMEMLIMIT` to 90% of VM memory unless overridden.

### Sign-in and onboarding

- **Console.** Check the [public base](#layout) and [seed logs](#deploying).
  Normal users register through `/console/`. For emergency access see
  [root admins](#2-master-keys-and-root-admins).
- **OAuth and MCP.** Use the platform issuer at `<public base>/oauth`.
  For a refused client metadata document, check `NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS`
  against [clientDocumentHosts](../../apps/api/cmd/cloud-launcher/main.go).
  Seed deploys the allowlist. To disable OAuth, set `NEXTGEN_OAUTH_ENABLED=false`
  and redeploy. `/oauth/*` then returns 404 ([ADR 082](../adrs/082-oauth-and-oidc-server.md),
  [ADR 092](../adrs/092-mcp-server.md)).
- **Workflows.** Inspect `provision-crm` and `provision-billing` under Vercel →
  Observability → Workflows → run → Decrypt. This requires permission to read
  project variables. From linked `apps/cloud-functions` use
  `npx workflow inspect runs --backend vercel --env preview --decrypt`
  or `--env production`. The [recorders](../../apps/cloud-functions/src/systems.ts)
  show what would be sent. Repeat sign-ins can start new runs.
- **Sign-ups.** Count `signup_completed` in Web Analytics → Events. Group by
  `utm_source`, `page` (`claim` for CLI) or `referrer_host`. Blockers can
  suppress browser events. Onboarding records `signup_*` for accounts under
  an hour old. Web Analytics counts page views independently of Speed
  Insights sampling.

### Scheduled jobs

[Vercel Cron](../../vercel.json) runs in production only. Open Settings →
Cron Jobs to view logs or run a job. A 401 means the bearer token is missing
or doesn't match the deployment's `CRON_SECRET`.

| Path | Schedule | Expected result |
| --- | --- | --- |
| [`/cron/jobs`](../../apps/api/internal/jobs/trigger.go) | Every minute | `jobs: drained due work` with `ran`. Work left after 4½ minutes waits for the next tick. A drain error returns 500 |
| [`/cron/events-retention`](../../apps/api/internal/audit/retention.go) | Hourly at :17 | `event retention: purged events` with the count older than 30 days. Look for `event retention: purge failed` on 500 |
| [`/cloud/cron/planetscale-metrics`](../../apps/cloud-functions/app/cloud/cron/planetscale-metrics/route.ts) | Every minute | Branches scraped and points sent across the org, including preview. Check `failures` even on 200. A 502 indicates a failed run, 503 means [missing configuration](#database-metrics) |

The [`jobs` daemon](../../vercel.json), the server's image started with
`daemon` as a Vercel Daemon in `fra1`, runs the first two on its own timers: it polls for due jobs
every second and purges hourly. The cron jobs stay as the fallback, so
`/cron/jobs` usually reports `ran` 0. It runs in production only. View it
under **Daemons** or with `vercel logs --query 'source:daemon'`. Its signals
in Axiom carry `zitadel.process=daemon`. To stop it without a deployment run
`vercel daemons scale jobs fra1=0`, and `vercel daemons scale jobs --reset`
to restore it. Background work then waits for the next cron call.

For a manual preview run use the **preview** secret and the
[automation bypass](#deployment-checks). This example runs retention.

```sh
curl -fsS -H "Authorization: Bearer $CRON_SECRET" \
  -H "x-vercel-protection-bypass: $VERCEL_AUTOMATION_BYPASS_SECRET" \
  "$PREVIEW_URL/cron/events-retention"
```

A retention purge deletes in batches of 10,000 events, each committed on its
own. One that exceeds 4½ minutes answers 500 and keeps what it deleted
(`deleted` on the log line); the next run goes on from there. Of two
purges at once, one can answer 200 while the other still deletes. For repeated
timeouts, verify the target and
[retention window](../quick-start/configuration.md#audit-event-retention).

## Observability and alerting

**Production monitors have no notification targets yet.** Start with
`nextgen: Service health` in Axiom (`zitadel-rsru`, EU), then `nextgen: API`,
`Database`, `Background work` or `CI`. Save filters with `"active": true`.
Vercel Observability keeps one day. Manage drains in the Vercel team and
datasets, dashboards and monitors in Axiom.

| Dataset | Source |
| --- | --- |
| `vercel` | Axiom integration log drain for both environments, including edge, build, firewall and runtime. Keep retention shortest here because records carry IP, location and user agent |
| `zitadel-server-traces` | Vercel trace drain `axiom-traces`, with the server's and the daemon's spans |
| `zitadel-server-metrics`, `zitadel-server-logs` | Server OTLP. Together with traces these form the `zitadel server` correlation group |
| `vercel-speed-insights`, `vercel-web-analytics` | Drains `axiom-speed` and `axiom-web` |
| `planetscale-metrics` | [Database metrics](#database-metrics) from cloud functions |
| `ci-github-traces`, `ci-turbo-metrics` | [GitHub Actions](../../.github/workflows/ci-traces.yml) and Turbo via `AXIOM_CI_TOKEN` |

### Server telemetry

Set these OTLP/HTTP URLs in Production. Leave `OTEL_EXPORTER_OTLP_ENDPOINT` and
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` unset. Enable preview exports of metrics
and logs only for the branch under investigation.
Keep ingest tokens in 1Password, scoped to their datasets. CI uses its own.

| Variable | Value |
| --- | --- |
| `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | `https://eu-central-1.aws.edge.axiom.co/v1/ingest/zitadel-server-metrics/metrics` |
| `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` | `https://eu-central-1.aws.edge.axiom.co/v1/ingest/zitadel-server-logs/logs`. The only copy of the daemon's logs in Axiom, since the `vercel` drain carries none. For the server it duplicates the drain |
| `OTEL_EXPORTER_OTLP_HEADERS` (sensitive) | `Authorization=Bearer%20<ingest token>`. Check encoding on 401 and dataset rights on 403 |

Without a traces URL the server and the daemon hand their spans to
[Vercel's trace collector](../../apps/api/cmd/cloud-launcher/main.go) in the
instance. Vercel shows them in the request's own trace, and `axiom-traces`
forwards them to `zitadel-server-traces`. If the collector fails, set
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` to
`https://eu-central-1.aws.edge.axiom.co/v1/ingest/zitadel-server-traces/traces`
and redeploy: spans then go straight to Axiom and are missing in Vercel.

Vercel keeps only traces a rule in Settings → Tracing samples, and bills per
span. The drain has sampling rules of its own. `/docs` is 95% of all requests
and not worth tracing: keep a 0% rule for it first in both lists. It drops the
edge spans of `/docs`; the drain still forwards the function and middleware
spans (seen 2026-12-24), although Vercel documents one decision per trace.

Filter `zitadel.server` by `deployment.environment.name` and `cloud.region`.
Spans and logs carry the short commit as version and the full revision in
OTLP. [Metrics omit both](../../apps/api/internal/instrumentation/zotel/resource.go)
to avoid new series per build.

- **Sampling.** The server samples every request, and the trace drain every
  request outside `/docs`, which never reach the server. Vercel can
  continue client-supplied trace IDs and sampling flags. Set
  `NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS=false` before lowering
  the server fraction. Sampling the drain alone orphans server spans
  ([ADR 080](../adrs/080-incoming-trace-context.md)).
- **Missing data.** Spans batch every second, metrics every 10 seconds, and
  a container exports what is left when Vercel stops it. Check `telemetry error`
  and whether the container logged `server shut down`.
- **Latency.** With span export on, use spans for request and statement
  duration. Set `NEXTGEN_INSTRUMENTATION_METRIC_DROP` empty to keep both
  histograms. Axiom accepts cumulative metrics. Set
  `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE=delta` only for a
  backend that requires it.

### Database metrics

Set these in Production for the [PlanetScale scraper](../../apps/cloud-functions/src/planetscale-metrics.ts).
Filter by `planetscale.database` and `planetscale.branch`. Use `prom::rate`
for cumulative counters to account for resets.

| Variable | Value |
| --- | --- |
| `PLANETSCALE_ORG` | `zitadel` |
| `PLANETSCALE_SERVICE_TOKEN_ID`, `PLANETSCALE_SERVICE_TOKEN` (sensitive) | Organization settings → Service tokens. Grant only `read_metrics_endpoints` |
| `PLANETSCALE_METRICS_OTLP_ENDPOINT` | `https://eu-central-1.aws.edge.axiom.co/v1/metrics` |
| `PLANETSCALE_METRICS_OTLP_HEADERS` (sensitive) | `Authorization=Bearer%20<ingest token>,X-Axiom-Metrics-Dataset=planetscale-metrics` |

### Enabling notifications

1. Route production sign-in, API, database and telemetry outages to
   incident.io and lower severities to Slack. Keep the `[P1]`–`[P3]`
   prefixes and component and source labels.
2. Monitor each source for missing data. Probe `/readyz` and the platform
   issuer's discovery document from outside Vercel so an outage cannot
   silence its own alert.
3. Watch ingest volume per dataset and Vercel spend notifications. Both
   drains and ingest cost money per GB. Keep automatic spend limits from
   pausing production.

## Rotating the master key

**Keep the previous key until every retained database passes the final
scan.** With two keys configured, the server [re-wraps project keys](../operations/encryption-keys.md#rotating-the-master-key)
at startup and keeps serving even if the scan fails.

1. Verify the files in `~/.zitadel/cloud/<environment>/` match the deployed
   key and admin. The script needs the current key (`master-key.jwk` or
   legacy `master-key.pem`), `master-key.b64`, `master-key.id`, `admin.json`
   and `admin-user.b64`. **Stop if the key is missing.** Even with `--force`
   the script treats a missing local key as initial setup. Finish any
   previous rotation first. For RSA, [check AES compatibility](../operations/encryption-keys.md#rotating-from-an-rsa-master-key)
   before proceeding.
2. Run `sh apps/cloud/setup-secrets.sh --force <environment>`. It archives
   the old key in `replaced-<time>/`, sets `MASTER_KEY_PREVIOUS_PEM_B64`
   and `MASTER_KEY_PREVIOUS_ID` on Vercel and installs a new AES key. Verify
   both keys in 1Password. Leave the root login unchanged.
3. Redeploy the **current** version. Start the function and confirm the
   launcher logs both key IDs. For Preview, do this for **each branch
   database** you keep. [Drop](#preview-cleanup) only disposable ones.
4. Once traffic moves, [remove every deployment still encrypting with the old key](https://vercel.com/kb/guide/how-to-stop-traffic-to-an-old-deployment-on-vercel)
   (`vercel remove <old-deployment-url>`). Let in-flight requests
   finish. Protected URLs still accept team and automation traffic. Removing
   a deployment also removes it as a rollback target. Old-key-only builds
   cannot read re-wrapped keys.
5. Redeploy with both keys again and send a request to start each function.
   Require a fresh `master key migration done` with **`rewrapped=0`** and
   no `error during master key migration` for each database. If rows changed,
   repeat the check. Resolve any error before continuing.
6. Remove `MASTER_KEY_PREVIOUS_PEM_B64` and `MASTER_KEY_PREVIOUS_ID` from
   that Vercel environment only and redeploy. Retain old keys in 1Password
   and offline until all backups needing them expire, then retire all
   copies including `replaced-<time>/`.

## Backups and restore

PlanetScale [backs up](https://planetscale.com/docs/postgres/backups)
branches every 12 hours by default. [Point-in-time recovery](https://planetscale.com/docs/postgres/backups/point-in-time-recovery)
covers the oldest retained backup through about five minutes ago.

Restore production to a **new branch**. Verify the data with `psql` and
confirm you have every master key the restored project keys need,
including both keys for a backup taken during rotation. Rebuild disposable
previews instead of restoring them.

- **Quarterly drill.** Restore to one hour ago, count rows in several
  tables, record the date and elapsed time here and delete the drill branch.
  Leave production settings unchanged.
- **Cutover.** Update **both** [database URLs](#database) with the new
  branch's credentials. Restored roles receive new passwords. Configure
  the matching keys, redeploy the current version and check `/readyz`
  and console sign-in.

## Starting an environment over

**This destroys the environment's data.** For recovery use
[Backups and restore](#backups-and-restore). For one preview, use
[branch cleanup](#preview-cleanup) and rebuild.

For an intentional full reset, verify the target and connect as the
migration role that owns the schema. Run `DROP SCHEMA zitadel_nextgen CASCADE;`.
Only for an emptied environment, use
`sh apps/cloud/setup-secrets.sh --force --new-admin <environment>` if replacing
both key and root login. Redeploy the current version to migrate and seed.

## Built-in schemas

The server resolves `https://zitadel.com/schemas/v1` identifiers from
embedded copies. Editors can fetch `/schemas/v1/user-schema.json` on the
deployment. Even on a preview its `$id` and `$ref` URLs use the canonical
host. To make those URLs resolve, forward `/schemas/v1/*` from `zitadel.com`
or run `node scripts/render-builtin-schemas.mjs` in that site's build.

- Keep the [renderer](../../scripts/render-builtin-schemas.mjs) aligned with
  `domain.WriteBuiltinJSONSchema`. Both set `$id` and resolve relative
  references in [the embedded schemas](../../apps/api/api/openapi/endpoints/schemas/).
  Missing built-in references fail the build.
- Keep the static rewrite ahead of legacy `/schemas/{schema_id}` routes.
  Check for `application/schema+json`, cross-origin reads, one hour of
  freshness and 404 for unknown files. The API stays at `/api/v1/projects/{project_id}/schemas`.
- Through alpha, production serves the latest `main`. Projects validate
  against `.zitadel/meta/`. To change the namespace, update `HOSTED_BASE`,
  the server default and `domain.KnownBuiltinSchemaBases` together, retaining
  older bases ([versioning](../design/schema-engine/versioning.md#published-copies)).

## Go import path

1. Wait until [`packages/go`](../../packages/go/) ships in `zitadel/zitadel`
   with a `packages/go/v5.x.y` tag. The [metadata](../../apps/cloud/go-import/public/index.html)
   names that repository. Its subdirectory field needs Go 1.25+.
2. [Pin the production public base](#layout) and redeploy **before** adding
   the shorter `go.zitadel.com` domain. Otherwise sign-in and claim links
   can land on the import page.
3. Add the domain under Vercel → Settings → Domains. Point its CNAME to
   `cname.vercel-dns.com` or use the DNS record Vercel specifies.
4. Check both the metadata and module resolution. A valid page alone can
   still point to a missing module.

```sh
curl -fsS 'https://go.zitadel.com/zitadel/v5/api?go-get=1' | grep 'name="go-import"'
go list -m go.zitadel.com/zitadel/v5@latest
```
