# Runbook: hosted cloud (Vercel + PlanetScale Postgres)

> **Code:** [`apps/cloud/`](../../apps/cloud/), the launcher in
> [`apps/api/cmd/cloud-launcher/`](../../apps/api/cmd/cloud-launcher/) and the
> repo-root [`vercel.json`](../../vercel.json)
> **Architecture:** [what each tool does and how the data ties together](../design/cloud/architecture.md)
> **Vercel project:** `zitadel/cloud` (renamed from `nextgen-preview-cloud`).
> Production answers at `preview.zitadel.com`, the docs' address that
> [`skills/zitadel/SKILL.md`](../../skills/zitadel/SKILL.md) gives agents;
> `nextgen-preview-cloud.vercel.app` and `nextgen-docs-zitadel.vercel.app`
> redirect there
> **PlanetScale:** organization `zitadel`, Postgres databases `production`
> and `preview`, both in AWS `eu-central-1`

The hosted cloud is the current `main`, built by Vercel from the repository.
The server runs in Frankfurt (`fra1`) against PlanetScale Postgres in the
same AWS region; the docs' and website's functions run in the five regions
of `vercel.json`'s top-level `regions`, Pro's limit, and the static services
from Vercel's CDN. **`main` is production:** every merge deploys. Every other branch
gets a preview deployment with a database of its own, except the Changesets
version PR's and the merge queue's (see [Deploying](#deploying)). Version
tags and their npm packages remain the self-hosted artifact; this cloud does
not run them.

## Layout

One Vercel deployment, seven [services](https://vercel.com/docs/services):

| Service | Built by | Serves |
|---|---|---|
| `server` | Go preset, rooted at the Go module `apps/api`; the build command enters the repo root and installs, because Vercel's Go builder runs no `installCommand`, and then runs `node_modules/.bin/turbo run deploy --filter=@zitadel/cloud`. turbo goes by its path because, unlike the JS builders, the Go builder puts no `node_modules/.bin` on `PATH`. `@zitadel/cloud`'s `build` compiles `apps/api/cmd/cloud-launcher` without the console (`-tags noconsole`), then `migrate` migrates, `seed` seeds and `deploy` hands the binary to the preset (`$VERCEL_OUTPUT_FILE`), none of them cached | `/api/*`, the API; its own root paths, `/console/runtime.json`, `/livez`, `/readyz`, `/csp-report`, `/cron/events-retention`, `/cron/events-webhooks` and the IdP callbacks (`/idp/{slug}/callback`, `/__nextgen/idp/{slug}/callback`); the OAuth authorization server's `/oauth/*` and its metadata, `/.well-known/oauth-authorization-server/*`, and the MCP endpoint's metadata, `/.well-known/oauth-protected-resource/*`; and until 1.0.0 the root paths of the API's resources (`/users`, `/flow`, … in one rule). Nothing else |
| `console` | Vite; `turbo run build` with `CONSOLE_BASE_PATH=/console/` and `CONSOLE_ADDON=../cloud-console`, which compiles in the cloud's add-on ([`apps/cloud-console`](../../apps/cloud-console/AGENTS.md)): it reports Vercel Web Analytics and Speed Insights, adds the unlisted sign-up page `/console/signup`, and adds Billing and Support to Settings, which until their systems are live say the cloud is free during the preview and point to GitHub issues, starts onboarding on each signed-in page and on the CLI's claim page, and reports `signup_completed` when the sign-in widget makes an account; in previews it also adds Email and sends the sign-in widget's calls through BotID's check in `cloud-functions`; the service serves the build where it lands, `apps/api/internal/staticui/console/dist` | `/console/*` (bare `/console` redirects to the slash form; `/ui/console` and `/ui/console/*` redirect here with a 307) |
| `docs` | Next.js; `turbo run build --filter=@zitadel/docs`, after `@zitadel/components`, `@zitadel/api-mock` and the `@zitadel/api` client the mock calls, which the live examples render, and the docs' typecheck. The build's cache key holds the deployment's ID, which Skew Protection bakes into it, so it never comes from the cache | `/docs` and `/docs/*`: pages, assets (`/docs/_next/`), search, `llms.txt`, each page's `.md` and the MCP server |
| `website` | Next.js; `turbo run build --filter=@zitadel/website`, after the atoms of `@zitadel/components` its showcase renders; keyed by the deployment's ID, as the docs' | `/`, the front page, `/changelog` (`/changelog/` redirects there) with its entries' pages and its feed under it, `/changelog/*`, and their assets at `/_next/*`; the host's `/llms.txt`; the host's favicons at `/favicon.ico` and `/favicons/*`, which the console, the login UI and the docs link; and every path no other service claims, which its 404 answers ([ADR 076](../adrs/076-error-pages-and-unmatched-routes.md)) |
| `cloud-functions` | Next.js; `turbo run build --filter=@zitadel/cloud-functions`, route handlers and the Workflow SDK's routes, no pages ([`apps/cloud-functions`](../../apps/cloud-functions/AGENTS.md), [ADR 084](../adrs/084-hosted-cloud-business-systems.md)); keyed by the deployment's ID, as the website's. It reads Zitadel live; Stripe and HubSpot are mocks, which send nothing. Production runs onboarding on them and answers everything else `503 cloud.not_live` | `/cloud/*`: the console add-on's calls (`/cloud/api/*`), the sign-in widget's calls through BotID's check (`/cloud/zitadel/*`), Stripe's webhooks (`/cloud/hooks/stripe`), the server's webhook wake hook (`/cloud/hooks/webhook-wake`, see [Operating](#operating)) and its cron routes (`/cloud/cron/*`, none scheduled yet). The wake-up queue's consumer (`/queues/webhook-wake` in the service) has no public path: only the queue calls it |
| `schemas` | Static files: `turbo run schemas --filter=@zitadel/cloud` renders them with [`scripts/render-builtin-schemas.mjs`](../../scripts/render-builtin-schemas.mjs) into `apps/cloud/dist/cloud-schemas`. The service is rooted at `apps/cloud`, whose `package.json` has no framework dependencies, so Vercel detects no framework: a service takes no `framework: null`, and a framework dependency there would change how it builds | `/schemas/v1/*`: the [built-in schemas](#built-in-schemas), as `application/schema+json`, fresh for an hour and readable from any origin |
| `go-import` | Static: one page, [`apps/cloud/go-import/public/index.html`](../../apps/cloud/go-import/public/index.html), no install or build | every path on the host `go.zitadel.com`: Go's vanity-import metadata for the client module, see [Go import path](#go-import-path) |

The console lives on the same origin, at `/console/` rather than a
self-hosted server's `/ui/console/`. The server's own console is switched
off and its console path set to `/console`, so the console links it derives
(claim, dashboard) point there; the session cookie and CSRF protection work
as in a self-hosted install. The function does not carry the console either:
the console service's build lands in the server's embed directory of the
same checkout, so `build-launcher.sh` compiles the launcher with `-tags noconsole`.
The server's `/console/runtime.json` lies under the console's path, so its
rewrite comes first in `vercel.json`, and a launcher test holds the mount,
the build's base and the console path together.

`/api/*` is the API's ([ADR 077](../adrs/077-api-path-prefix.md)): its
rewrite to the server comes first, so no service can take a path under it.
Until 1.0.0 the server also answers the API's root paths, with a
`Deprecation` header, through one rule that names the API's resources. The
list is fixed: a client released before the prefix calls only operations it
knows, so a resource added since needs no root rule. The server gets nothing
but these and its own root paths; every other path is the website's, whose
404 answers it, so a scanner's or a typo's request never starts the server's
function. A launcher test (`apps/cloud/launcher`) resolves each of the
server's paths through `vercel.json`.

`/telemetry/mixpanel/*` goes to the cloud's functions, which relay it to
Mixpanel's EU API, `api-eu.mixpanel.com`
(`apps/cloud-functions/src/telemetry.ts`). The CLI's usage analytics and
the server's service ping send to Mixpanel through it once Mixpanel is no
longer paused: keep it, ahead of the website's catch-all.

The docs' live examples mock the flow API in the browser with a service
worker scoped to `/docs/`, so the mock never answers for the console on the
same origin.

Every service shares the origin, and with it a signed-in user's session, so
each response carries security headers:

- `vercel.json`'s top-level `headers` reach every service's responses (not
  its own redirects): `nosniff`, `Referrer-Policy`, `X-Frame-Options` and a
  `Permissions-Policy` disabling camera, microphone and geolocation.
  Passkeys and clipboard remain available.
- Each service sends its own Content-Security-Policy: the console's enforced
  and report-only policies in its service's `headers` (a server test holds
  them to the server's policy for the same page, plus Vercel's toolbar), the
  docs' and the website's from their `next.config` and, per prerendered page,
  their build adapter (`csp-adapter.mjs`), the server's from the Go code.
  Violations go to the server's `/csp-report`.
- The console's enforced policy covers inline script. The docs' and the
  website's enforced policies list each prerendered page's inline scripts by
  hash. Every other URL gets the prerendered 404's policy, so the 404
  hydrates; unknown docs slugs reach that 404, in the docs layout.
- HSTS is Vercel's default: zitadel.com is on the preload list with its
  subdomains, so the cloud's host needs no `includeSubDomains` or `preload`
  of its own.

The launcher pins what follows from this layout (listen address from
`PORT`, console off with its links at `/console`, idle connections kept
open) and defaults the rest (platform project bootstrapped, JSON logs, public
base from Vercel's URL, a request waiting for its audit event, the OAuth
authorization server on, with the hosts it takes client documents from).
Any `NEXTGEN_*` variable overrides a default. The URLs Vercel serves a
deployment at are added to `NEXTGEN_SERVER_CONSOLE_ORIGINS`, never replaced
by it.

In production, Vercel's URL is `VERCEL_PROJECT_PRODUCTION_URL`, which Vercel
sets to the project's shortest production domain. The public base is where
the claim and dashboard links point and the only origin the console signs in
from, so adding a domain shorter than `preview.zitadel.com` moves both there
on the next deploy, unless `NEXTGEN_SERVER_PUBLIC_BASE` pins it first.

## Built-in schemas

The server names its built-in schemas (the user schema, the flow definition,
the IdP connection, branding and the documents they `$ref`) by URL under its
`schema.builtin_public_base`, `https://zitadel.com/schemas/v1`. The base is
an identifier namespace: the server resolves these documents from the copies
it embeds and never fetches them. The `schemas` service publishes each
document for editors and people under the same path on this project:
`/schemas/v1/user-schema.json` answers with the document whose `$id` is
`https://zitadel.com/schemas/v1/user-schema.json`.

- **The build** renders every file in `api/openapi/endpoints/schemas/` the
  way the server renders it for its own validator
  (`domain.WriteBuiltinJSONSchema`): `$id` set to the document's URL, every
  relative `$ref` resolved against it, nothing else changed. It fails when a
  `$ref` names a document under the base that is no built-in, so an editor
  that follows one never meets a 404. The renderer is Node rather than the
  server's Go because only a Go service's build has a Go toolchain on Vercel,
  and the services build in no fixed order. A change to one renderer belongs
  in the other.
- **The routes:** the top-level rewrite sends `/schemas/v1/*` to the service,
  ahead of the server's rule for the API's root paths, which takes `/schemas`
  too; a name that is no built-in is the
  service's 404. The API keeps `/api/v1/schemas` and `/api/v1/schemas/{schema_id}`,
  and until 1.0.0 `/schemas` and `/schemas/{schema_id}`: a schema id never holds a
  slash.
- **zitadel.com** answers for the namespace itself by forwarding
  `/schemas/v1/:path*` to this project, or by running
  `node scripts/render-builtin-schemas.mjs` in its own build. Until it does,
  the identifiers do not resolve, which nothing in the product needs.
- **Previews** serve the same documents. One fetched from
  `cloud-….vercel.app` still says it is
  `https://zitadel.com/schemas/v1/<name>`, and its `$ref`s lead there.
- **Versions:** through alpha, `/schemas/v1/` serves main's latest, while
  editors validate against the copies `zitadel project create` writes into a project's
  `.zitadel/meta/`. What `v1` promises across releases is decided before 1.0
  ([schema versioning](../design/schema-engine/versioning.md#published-copies)).
- **Changing the namespace** means changing `HOSTED_BASE` in the renderer
  together with the server's default base (the renderer's tests hold the two
  equal) and adding the new base to `domain.KnownBuiltinSchemaBases`, so every
  identifier minted under an earlier one keeps resolving.

## Database

Two variables in both Vercel environments: `CLOUD_DATABASE_URL`, the pooled
URL (PgBouncer, port 6432) the server serves from with at most four
connections per function instance, because a burst starts new instances
and each holds its own, while the four are shared by every request the
instance has in flight ([Operating](#operating)); and
`CLOUD_MIGRATOR_DATABASE_URL`, the direct URL (port 5432) the build
migrates through, because migrations hold a session advisory lock.

- **Production** is the PlanetScale database `production`. Both URLs name
  its `postgres` database.
- **Previews** live on the separate PlanetScale database `preview`. Both
  URLs name its `postgres` database with a role that may create databases;
  the launcher swaps in the preview's own: one per Git branch, named
  `preview_<branch>_<hash>`
  ([`database.go`](../../apps/api/cmd/cloud-launcher/database.go)). The build
  creates it when it is missing, stamps it with the branch and the time of
  the deployment (a database comment), migrates and seeds it; the function
  serves from it. Previews start empty and never see production data.
- **Cleanup:** [`preview-cleanup.yml`](../../.github/workflows/preview-cleanup.yml)
  drops a branch's database once its pull request from this repository
  merges (`launcher drop-preview <branch>`), and every day each database
  whose stamp is older than 30 days (`launcher drop-preview --idle-days
  30`). That sweep also takes an open pull request nobody pushed to for
  30 days; its next push starts it empty. A database without a stamp's
  deployment time is kept and logged, and so is one a deployment stamps
  while the sweep runs. The branch's preview deployments
  stay up, without a database.
  - **By hand:** run the workflow from the Actions tab. It lists what the
    sweep would drop; tick *Drop* to drop it.
  - **The secret:** the workflow expects the repository secret
    `CLOUD_PREVIEW_MIGRATOR_DATABASE_URL`: a role of the PlanetScale
    database `preview` (whose `main` PlanetScale calls a production
    branch) that inherits `postgres`, its database `postgres`, port 5432,
    as Vercel's **Preview** `CLOUD_MIGRATOR_DATABASE_URL` is. Never
    production's: the launcher refuses a URL whose database holds the
    server's schema, as production's does. Set it with `gh secret set
    CLOUD_PREVIEW_MIGRATOR_DATABASE_URL --repo zitadel/nextgen`, which
    prompts for the value.
  - **Ownership:** only a database's owner, or a role that inherits it, may
    drop it. The launcher creates preview databases as `postgres`, so any
    role inheriting `postgres` can. One the builds' role created as itself,
    before the launcher did that, only that role can, until the dashboard's
    *Reassign objects* on it (Settings, Roles) hands its databases to
    `postgres`; the builds keep working, as they inherit `postgres`.
  - **One database by hand,** on `preview`:

    ```sql
    SELECT datname, shobj_description(oid, 'pg_database') AS stamp
    FROM pg_database WHERE datname LIKE 'preview\_%' ORDER BY 2;
    DROP DATABASE "preview_…" WITH (FORCE);
    ```

## One-time setup

### 1. PlanetScale

Two Postgres databases in AWS `eu-central-1`, so production never shares a
cluster, a connection budget or an admin role with pull request code:

- **`production`**, highly available once anyone depends on it. Two roles
  on its `main` branch: one inheriting `pg_read_all_data` and
  `pg_write_all_data` for the running server, and one inheriting `postgres`
  for the migrations (they create extensions and the schema and set
  database options).
- **`preview`**, single node. One role inheriting `postgres`
  (`vercel-preview-migrator`): it creates the preview databases, migrates
  them and serves from them. The launcher creates each as `postgres`, which
  then owns it, so the cleanup's role can drop it (Database, cleanup);
  without `CREATEDB` of its own the role still may, as `postgres` has it.

### 2. Master keys and root admins

Each environment has a master key of its own and a root admin of its own,
both kept in 1Password. A preview runs pull request code; with its own key, a
preview never holds the key that unwraps production's data
([ADR 029](../adrs/029-cryptography-secrets-and-key-lifecycle.md)).

```sh
corepack pnpm install --frozen-lockfile
sh apps/cloud/setup-secrets.sh --email admin@zitadel.com production preview
```

[`setup-secrets.sh`](../../apps/cloud/setup-secrets.sh) mints, per
environment, an AES-256 master key (a JSON Web Key, wrapped with `A256KW`) with the id
`cloud-<environment>-<year>-<month>`
and a root admin ([`admin-document.mjs`](../../apps/cloud/admin-document.mjs):
a random password, the bootstrap document with its PBKDF2 hash, the ids
`user_platformadmin` and `team_platformadmin` in the platform project), writes
them owner-only under `~/.zitadel/cloud/<environment>/`, and replaces the
three variables below for that environment on Vercel. With the 1Password CLI
on `PATH` and `OP_VAULT` set, it stores the key as a document item and the
login as a login item; otherwise store `master-key.jwk` and `admin.json` by
hand. Losing a master key makes every project key of that environment
unwrappable; losing the admin password means a new document and, for
production, a password reset by hand.

The next deployment's build imports the document and skips it once the user
exists, so the password 1Password holds stays valid. Every preview database
starts empty and its first build imports the preview root admin: one login
opens every preview.

The launcher names the root admin (the document's `header.id`) the
deployment's platform operator, who administers every project
([ADR 075](../adrs/075-platform-operators.md)), and refuses to start with a
document that names no user id.
To name others, such as support staff, set `NEXTGEN_PLATFORM_OPERATORS` to
their platform-project user ids, comma-separated and the root admin included;
the server grants and revokes to match at its next start.

### 3. Vercel project

Settings: no Root Directory (the repository root holds `vercel.json`),
Node.js 24, production branch `main`, preview deployments on, Web Analytics
and Speed Insights enabled (their tabs in the project), Cron Jobs enabled
(the [event retention](#operating) purge and the hourly round of
[webhook delivery](#operating) run from them). Deployment
Protection stays on Vercel Authentication.

Environment variables (add secrets with
`vercel env add NAME production --sensitive --yes`, value on stdin):

| Name | Target | Value |
|---|---|---|
| `CLOUD_DATABASE_URL` | Production; sensitive | `production`, the server's role, port 6432, database `postgres` |
| `CLOUD_MIGRATOR_DATABASE_URL` | Production; sensitive | `production`, the migrations' role, port 5432, database `postgres` |
| `CLOUD_DATABASE_URL` | Preview; sensitive | `preview`, its role, port 6432, database `postgres` |
| `CLOUD_MIGRATOR_DATABASE_URL` | Preview; sensitive | `preview`, its role, port 5432, database `postgres` |
| `MASTER_KEY_PEM_B64` | Production; sensitive | production's `master-key.b64` (`setup-secrets.sh`) |
| `MASTER_KEY_PEM_B64` | Preview; sensitive | preview's `master-key.b64` |
| `MASTER_KEY_ID` | Production | production's `master-key.id`, `cloud-production-<year>-<month>` |
| `MASTER_KEY_ID` | Preview | preview's `master-key.id`, `cloud-preview-<year>-<month>` |
| `MASTER_KEY_PREVIOUS_PEM_B64` | Production or Preview; sensitive; only during a rotation | the key being rotated out, which `setup-secrets.sh --force` sets |
| `MASTER_KEY_PREVIOUS_ID` | Production or Preview; only during a rotation | its id |
| `CRON_SECRET` | Production; sensitive | `openssl rand -hex 32`, kept in 1Password: the token the [event retention](#operating) and [webhook delivery](#operating) cron jobs send the server, and the wake-up queue's consumer with them; the build fails without it |
| `CRON_SECRET` | Preview; sensitive | another one: a preview's build fails without it too, although no cron job runs there; it starts a run on a preview by hand |
| `WEBHOOK_WAKE_SECRET` | Production or Preview; sensitive; optional | `openssl rand -hex 32`, kept in 1Password: turns on the [wake-up for webhook delivery](#operating). The server sends it to `/cloud/hooks/webhook-wake`, and the functions check it. Unset, webhooks are delivered by the hourly cron job alone |
| `WEBHOOK_WAKE_URL` | Preview; sensitive; optional, with the secret | where the server calls the wake hook instead of the deployment's own `/cloud/hooks/webhook-wake`. A preview needs it: its URL sits behind Vercel Authentication, which refuses the server's call unless the URL carries the bypass secret as Vercel's `x-vercel-protection-bypass` query parameter |
| `CONSOLE_SPEED_INSIGHTS_SAMPLE_RATE` | Production, Preview | `0.01`: the share of console page loads that send Speed Insights, `0` to `1`; unset sends every one |
| `DOCS_SPEED_INSIGHTS_SAMPLE_RATE` | Production, Preview | `0.01`: the same for the docs |
| `WEBSITE_SPEED_INSIGHTS_SAMPLE_RATE` | Production, Preview | `0.01`: the same for the website |
| `BOOTSTRAP_ADMIN_USER_JSON_B64` | Production; sensitive | production's `admin-user.b64`: the root admin document |
| `BOOTSTRAP_ADMIN_USER_JSON_B64` | Preview; sensitive | preview's `admin-user.b64` |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | Production; optional | Axiom's per-dataset OTLP/HTTP URLs: `https://eu-central-1.aws.edge.axiom.co/v1/ingest/zitadel-server-traces/traces` and `…/zitadel-server-metrics/metrics`. Set, the launcher turns that signal's export on; unset, the server exports nothing for it (**Traces and metrics** under [Operating](#operating)). Previews leave them unset, so a preview's server exports nothing; to look at one, set them for its branch. Axiom needs a dataset per signal, so the generic `OTEL_EXPORTER_OTLP_ENDPOINT` stays unset |
| `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` | Production; optional | `…/v1/ingest/zitadel-server-logs/logs`: the server's log records over OTLP. The log drain already carries every line to the `vercel` dataset, so with this set each line arrives twice ([Observability](#observability-and-alerting)) |
| `OTEL_EXPORTER_OTLP_HEADERS` | With an endpoint; sensitive | `Authorization=Bearer%20<Axiom ingest token>`, the token kept in 1Password. The value is OpenTelemetry's `key=value` form: `Authorization: Bearer …` makes Axiom answer 401, and a token without ingest rights on the dataset 403 |
| `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE` | Any; optional | `delta` for a backend that takes only delta metrics; unset, metrics are cumulative, OpenTelemetry's default, which Axiom takes |
| `PLANETSCALE_ORG` | Production; optional | `zitadel`: the PlanetScale organization whose branches the [database metrics](#operating) cron job scrapes |
| `PLANETSCALE_SERVICE_TOKEN_ID`, `PLANETSCALE_SERVICE_TOKEN` | Production; sensitive; optional | a PlanetScale service token with only `read_metrics_endpoints` (Organization settings → Service tokens), kept in 1Password |
| `PLANETSCALE_METRICS_OTLP_ENDPOINT` | Production; optional | the full OTLP/HTTP metrics URL the job sends to, for Axiom `https://eu-central-1.aws.edge.axiom.co/v1/metrics`. Without it or the three above, the job answers 503 and sends nothing |
| `PLANETSCALE_METRICS_OTLP_HEADERS` | Production; sensitive; with the endpoint | its headers, in `OTEL_EXPORTER_OTLP_HEADERS` form: for Axiom `Authorization=Bearer%20<ingest token>,X-Axiom-Metrics-Dataset=planetscale-metrics` |
| `NEXTGEN_PLATFORM_OPERATORS` | Production or Preview; optional | the platform operators' user ids, comma-separated; unset means the root admin alone |
| `ENABLE_EXPERIMENTAL_COREPACK` | Production, Preview | `1`: the builds run package scripts that call `pnpm`, which must be the workspace's pinned version |
| `TURBO_TELEMETRY_DISABLED` | Production, Preview | `1`: turbo sends no telemetry from the builds, as in CI |
| `TURBO_PLATFORM_ENV_DISABLED` | Production, Preview | `1`: stops turbo listing, under every task, each project variable `turbo.json` does not pass; the JS builds are not meant to see them (strict environment mode) |
| `CLOUD_PRODUCTION_BRANCH` | Production; only while testing a pull request as production | the branch production deploys from; unset means `main` (see Deploying) |

The cloud functions read no Stripe or HubSpot key yet: their systems are
mocks ([ADR 084](../adrs/084-hosted-cloud-business-systems.md) §9), and each
live adapter adds its variables to this table. Two project settings serve
them already: "Automatically expose System Environment Variables" stays on,
since the Workflow SDK picks Vercel's world from `VERCEL_DEPLOYMENT_ID`, and
Protection Bypass for Automation gives a preview's functions
`VERCEL_AUTOMATION_BYPASS_SECRET`, which their calls to the preview's own
server carry.

Database URLs take the form PlanetScale's Connect dialog gives,
`postgresql://<role>.<branch id>:<password>@<host>:<port>/postgres?sslmode=verify-full&sslrootcert=system`,
without pool parameters: the launcher adds them.

Every other variable is a leftover; delete it. `NEXTGEN_*` variables
override the launcher's defaults on purpose, so a stale one changes the
deployment.

The build parses everything the function needs to start (the master key,
its id, the serving URL, the admin document), so a variable that is missing
or garbled fails the build and the serving deployment stays.

### 4. Firewall rules

The edge's rate limits ([ADR 078](../adrs/078-abuse-prevention-in-layers.md)
§2) are project state, not part of a deployment: custom rules of the
project's Vercel Firewall, each counting per address in a fixed window of
60 s. `vercel firewall rules list --project cloud --scope zitadel` shows them.

| Rule | Matches | Limit per address |
|---|---|---|
| `server-per-address` | every path the server answers: `/api/*`, its own root paths and, until 1.0.0, the API's root paths | 3000 |
| `credential-free-operations` | `createProject` and `getProjectClaimWindow`, with and without the API's prefix | 30 |
| `cloud-account-ensure` | `POST /cloud/api/account/ensure`, which can start workflow runs | 20 |
| `telemetry-proxy` | `/telemetry/mixpanel/*` | 300 |

- **Log first.** Published on 2026-11-10 with the exceed action `log`, which
  blocks nothing. A rule enforces once a week of traffic shows nobody
  legitimate near its limit, a customer's relay or a CI runner's shared
  address in particular:

  ```sh
  vercel firewall traffic list --action log --dimension rule --dimension ip --project cloud --scope zitadel
  vercel firewall rules update <rule> --rate-limit-action rate_limit --project cloud --scope zitadel
  vercel firewall diff --project cloud --scope zitadel
  vercel firewall publish --project cloud --scope zitadel
  ```

- **A change is a draft until published.** `rules add`, `update` and `remove`
  stage it; `publish` makes every staged change live at once, `discard` drops
  them.
- **The server's root paths are listed in the rule.** A resource added to
  `vercel.json`'s rule for the API's root paths belongs in
  `server-per-address` too, and so does any other root path `vercel.json`
  sends to the server, such as `/oauth/*` and the two
  `/.well-known/oauth-*` prefixes; paths under `/api/` need nothing.
- **No challenge on API paths:** the CLI and the SDKs cannot answer one.
  Attack Mode (`vercel firewall attack-mode`) is an incident switch for
  browser paths only.

## Deploying

- **Production:** every push to `main`. The `server` build migrates and
  seeds the production database **before** the deployment goes live. The
  launcher refuses to change production from any branch but the production branch
  (`CLOUD_PRODUCTION_BRANCH`, `main` when unset), so promoting a preview
  (which rebuilds with production variables) or a CLI `vercel deploy --prod`
  from a feature branch fails its build instead of changing the schema. A
  failed build leaves the previous deployment serving.
- **Testing a pull request as production** before it merges: point the
  project's production branch (Settings → Environments → Production →
  Branch Tracking) at the pull request's branch, set
  `CLOUD_PRODUCTION_BRANCH` (Production) to the same branch, and push a
  commit that changes a file: the project skips deployments of commits
  that change nothing ("Skip deployments when there are no changes to the
  root directory"), so an empty commit deploys nothing. Every push then
  deploys production from that branch, **migrations included**: only test
  migrations this way that `main` will receive unchanged.
  Afterwards point the production branch back at `main` and delete
  `CLOUD_PRODUCTION_BRANCH`.
- **A CLI deployment** (`vercel deploy` from a checkout) carries no Git
  metadata, so pass the branch and commit as build variables:
  `--build-env VERCEL_GIT_COMMIT_REF=<branch> --build-env VERCEL_GIT_COMMIT_SHA=<sha>`.
  The branch picks a preview's database and must match the production
  branch for a `--prod` deployment.
- **Previews:** every push to any other branch, docs-only and SDK-only
  branches included. There is no skip step: Vercel does not run a
  service's `ignoreCommand`, and most branches touch something the
  deployment builds from anyway.
- **The Changesets version PR gets no preview.** `git.deploymentEnabled`
  in `vercel.json` turns off deployments of `changeset-release/*`, so
  Vercel starts none. `release-publish.yml` force-pushes that branch after
  most merges to `main`, and it only bumps versions and changelogs: a
  preview would differ from production in the server's version string
  alone. Once merged, the release builds as production and runs
  production's [deployment checks](#deployment-checks).
- **The merge queue gets no preview.** The queue tests each pull request
  on a temporary branch, `gh-readonly-queue/main/pr-<number>-<sha>`, and
  `git.deploymentEnabled` turns off deployments of `gh-readonly-queue/**`
  (a single `*` would stop at the branch's second `/` and match nothing).
  The pull request already has its preview, and the commit the queue lands
  on `main` deploys as production. A preview per queue branch would build
  every service again and leave one more database behind for every
  queued pull request.
- **Dependabot pull requests get no preview.** `git.deploymentEnabled`
  turns off deployments of `dependabot/**`. Vercel credits a bot's
  deployment to a team member, who gets its failure emails, and the pull
  request's CI builds the same code. To check a dependency bump on a
  preview, push it to a branch of your own.
- **Migrations must be expand/contract.** The previous deployment serves on
  the new schema until the new one is live, and Instant Rollback promotes
  an older deployment without touching the schema.
- **Startup neither migrates nor seeds:** the serving function refuses
  `--migrate` and starts the server with `--seed=false`, so starting an
  instance writes nothing. The build's `seed` step
  (`launcher seed`, after `migrate`) runs the server's `seed` command with the
  function's own configuration, through the pooled URL: it creates the
  platform project, deploys the server's defaults to it, imports the root
  admin and reconciles the platform operators. A seeding that fails fails
  the build, and the previous deployment keeps serving.
  - Two builds of one database seed one after the other: the step holds a
    session advisory lock through the direct URL while it seeds.
  - The seeding makes the deployment's URL the platform project's primary
    origin, so the build needs it: Vercel's system environment variables
    (Environment Variables, "Enable access to System Environment
    Variables") or `NEXTGEN_SERVER_PUBLIC_BASE`. Without either the step
    fails and says so.
  - The step exports no telemetry, whatever backend the environment names:
    its lines are in the build log, as the migration's are.
  - A function that starts on a database no build seeded exits with
    `the platform project does not exist`.
  - The build owns the platform project's release and primary origin from
    then on: a start repairs nothing, and a change made by hand lasts until
    the next deployment's seeding. Each start reads what the seeding left and
    logs an `ERROR` line that starts `platform project:` when the console
    cannot sign anyone in: nothing is deployed to the deployment's public
    base, or the project no longer lists it as a primary origin. Redeploy the
    current deployment to seed again.
- **The server's defaults must be expand/contract too.** The platform project
  is deployed from them by the build's `seed` step, before the deployment is
  live, so the previous deployment serves the new defaults until the
  production domains move, and keeps serving them when a later step of the
  build or the deployment's checks fail. Instant Rollback keeps them: a
  seeding never replaces a deployment a newer build made. A default that
  turns out wrong is fixed by shipping a corrected one.

## Deployment checks

Every deployment is tested once Vercel built it, on its own URL
(`cloud-<hash>-zitadel.vercel.app`, never a production alias):
[`deployment-checks.yml`](../../.github/workflows/deployment-checks.yml) runs each
service's contract suite through
[`deployment-suite.yml`](../../.github/workflows/deployment-suite.yml), which
owns dependency installation, suite selection and screenshot uploads. The suites
run against the deployment, today the docs'
([`apps/docs/AGENTS.md`](../../apps/docs/AGENTS.md)), the console's
([`e2e/console/README.md`](../../e2e/console/README.md)) and the built-in
schemas' ([`e2e/schemas/`](../../e2e/schemas/)), and on a preview the CLI's
([`e2e/cli/`](../../e2e/cli/)), as the turbo tasks
`pnpm check:cloud` runs [by hand](#checking-a-deployment-by-hand). The console's
signs nobody in: it checks how `vercel.json` routes the console's paths, the
API's prefix and the Mixpanel proxy, and that the signed-out console comes up, down to the login widget's first step,
which needs the server and its database behind it. The schemas' fetches every
built-in from `/schemas/v1/` and compares it with the deployed commit's own
rendering, checks the headers `vercel.json` gives them, and that
`/api/v1/schemas`, and until 1.0.0 `/schemas`, reach the API; it needs no
browser. The CLI's packs this commit's
CLI, as `@zitadel/release#pack` does, and drives it with `--non-interactive --json`
from an empty directory: `project create --server <deployment>` creates a project,
then `deploy`, `variable set` and `list`, `origin add` and `list`,
`deployment list` and `deployment rollback` run on it, and a browser signs up on the
console to finish the `claim` the CLI starts. Each run leaves that project in
the deployment's database, so only previews run it, and it skips the
production domain. The CLI never holds the bypass secret: it reaches the
deployment through a local proxy, as through a company's TLS-inspecting one,
that adds it ([`bypass-proxy.ts`](../../e2e/cli/support/bypass-proxy.ts)).
What starts it, and where the result lands, depends on the environment:

- **A preview:** the `deployment_status` event Vercel posts to GitHub. The
  checks land on the pull request under each suite's caller (`docs`, `console`,
  `schemas`, `cli`), with a nested `<suite> (Preview)` job.
- **Production:** [`production-checks.yml`](../../.github/workflows/production-checks.yml),
  on the `vercel.deployment.ready` dispatch Vercel sends once the deployment
  is built, before its Deployment Checks run. It calls the same jobs and sets
  one commit status per suite on the deployed commit, `docs (Production)`,
  `console (Production)` and `schemas (Production)`; the CLI's suite does
  not run. A deployed commit from
  before the schemas service passes the last with nothing to check. A dispatch runs the workflow as it is on `main`: a
  change to it takes effect once merged.
- The suites reach the protected deployment with the project's Protection
  Bypass for Automation secret, which the workflow expects as the repository
  secret `VERCEL_AUTOMATION_BYPASS_SECRET`. To set it from the project's
  settings without printing it:

  ```sh
  npx -y vercel@63.1.2 api "/v9/projects/cloud?teamId=team_IDtOs36TGPOejsKm40wr1p3C" \
    | jq -r '.protectionBypass | keys[0]' \
    | gh secret set VERCEL_AUTOMATION_BYPASS_SECRET --repo zitadel/nextgen
  ```

  Regenerating the secret in the project settings invalidates it: set it
  again.
- **Nothing uploaded may hold a secret:** the repository is public, so
  anyone signed in to GitHub can download a run's artifacts. Against a
  deployment a suite records no traces and writes no HTML report, and the
  workflow uploads its screenshots alone: a trace holds every request's
  headers, the bypass secret among them, and so does the error of a request
  that failed, which `error-context.md` and the HTML report keep. A
  screenshot holds what the page shows, so a test whose page shows a secret
  turns screenshots off. The errors reach the log and the annotations, where
  GitHub masks the repository's secrets; it masks a secret the suite mints at
  runtime, such as a session token, only once the job registers it
  (`::add-mask::`). A suite added later, the server's too, follows the same
  rule.
- **Reading a red check**, in this order: the check's name says the service
  and the environment (production's status links its run); its annotations
  name the failing contract (the test's title) and list every URL that
  failed; the run's summary names the deployment and the command that
  reproduces the run; a failed browser test's screenshots are the
  `docs-deployment-screenshots`, `console-deployment-screenshots` or
  `cli-deployment-screenshots` artifact (the schemas' suite runs no browser
  and uploads nothing). The CLI's annotations quote what the failing command
  printed.
  A flaky production run is run
  again from that run's page: it reports on the same commit again.
- `gh workflow run deployment-checks.yml --ref <branch> -f url=https://cloud-….vercel.app`
  runs the workflow without a new deployment; it reports `docs / docs (dispatch)`,
  `console / console (dispatch)` and `schemas / schemas (dispatch)`, never
  production's statuses, and with `-f cli=true` `cli / cli (dispatch)`: only for
  a preview's URL. A change to `deployment-checks.yml` needs no dispatch: a `deployment_status` run uses
  the file as it is on the deployed commit, so the branch's own preview
  checks it.
- **Holding production back on it:** in the project's Build & Deployment
  settings, Deployment Checks, add the GitHub checks `docs (Production)`,
  `console (Production)` and `schemas (Production)` and let them block. Vercel then assigns the
  production domains only once the statuses pass, so a red deployment never
  replaces the one serving (Force
  Promote on the deployment's page bypasses it). Until then a red status
  only shows on the commit while the deployment already serves. A check
  added there has to come from `production-checks.yml`: one that starts on
  `deployment_status` waits for the very domains it holds back.

### Checking a deployment by hand

`pnpm check:cloud` runs every deployment suite from a checkout against the
deployment `CLOUD_URL` names: the turbo tasks the workflow runs, side by side,
and on past a suite that fails, so one run says what works and what does not.
The production domain is public; any other URL of the project, a preview's or
a deployment's own, needs the bypass secret:

```sh
corepack pnpm --filter @zitadel/e2e exec playwright install chromium   # once
CLOUD_URL=https://preview.zitadel.com pnpm check:cloud

export VERCEL_AUTOMATION_BYPASS_SECRET="$(npx -y vercel@63.1.2 api "/v9/projects/cloud?teamId=team_IDtOs36TGPOejsKm40wr1p3C" | jq -r '.protectionBypass | keys[0]')"
CLOUD_URL=https://cloud-….vercel.app pnpm check:cloud
```

`--filter=@zitadel/docs` runs the docs' suite, `--filter=@zitadel/e2e` the
console's, the schemas' and the CLI's; a red check's summary names the command
that runs its suite alone. The CLI's suite skips the production domain; never
point it at a production deployment's own URL, where it would leave a project
in production's database. A new suite is a turbo task that
`check:cloud` lists, a caller job in `deployment-checks.yml`, a selection arm in
`deployment-suite.yml` and, unless it writes to the deployment as the CLI's
does, a status in `production-checks.yml`'s
`SUITES`.

## Running the cloud locally

`pnpm run cloud` runs this deployment at
http://localhost:3000: `vercel dev -L` over `vercel.json`, every service behind
the deployment's own routes on one origin, the server on SQLite. No Vercel
account, link or secret is involved, and Go need not be installed: Vercel's Go
builder downloads the version `apps/api/go.mod` names. `CLOUD_DEV_PORT` moves the port;
`CLOUD_DEV_DEBUG=1` shows why a service did not start, which `vercel dev` logs
only at debug level.

[`scripts/run-cloud.mjs`](../../scripts/run-cloud.mjs) builds what the
services read from disk (the packages the console's and the docs' builds
import, the docs' generated sources), mints a throwaway master key and root
admin under `.zitadel/local/cloud/` on the first run, and starts
`vercel dev`. Sign in to `/console/` with the login in
`.zitadel/local/cloud/admin.json`. The SQLite database lives beside it, so a
restart keeps its state; deleting the directory starts over.

`vercel dev` reads `vercel.json` and nothing else (it ignores
`--local-config`), so what it needs lives there, in fields a deployment does
not use:

- The `server` service is rooted at the Go module, `apps/api`, and its
  `entrypoint` names `cmd/cloud-launcher/main.go` there. In dev, Vercel's Go
  builder builds that package and starts it on `$PORT`; a
  deployment's build command compiles the same package through turbo, and
  the builder takes that binary instead. Without
  `CLOUD_DATABASE_URL` and outside a deployment, the launcher serves from
  SQLite and migrates it at startup. A local run has no build step, so its
  server also seeds when it starts.
- The `console` service's `devCommand` builds it with the add-on
  (`CONSOLE_ADDON`), as a deployment's build command does, and serves the
  build behind the same service rewrites a deployment serves it behind. Its dev server
  cannot sit behind those rewrites, so its live loop stays
  `turbo run dev:real --filter=@zitadel/console`. `NODE_ENV` is set because `vercel dev` runs dev
  commands under `development`, which makes `vite build` a development build.
- The `schemas` service's `devCommand` renders the built-in schemas and serves
  them (`--serve`): `vercel dev` wants a dev server for every service, a
  static one too, and refuses to start without one.
- The console's fallback to its `index.html` leaves `assets/` out. `vercel dev`
  cannot see a service's files, so a fallback for every path would answer the
  console's scripts with the page. A deployment answers a missing asset with a
  404 instead of the page.

The docs and the website run `next dev`. `.vercelignore` keeps `vercel dev`
from watching what no deployment is built from, the desktop app's worktrees
among them, and keeps a CLI deployment from uploading it.

In a desktop-app worktree, which sits in the main checkout's
`.claude/worktrees/`, it runs the worktree's `vercel.json` and services.
`vercel dev` runs the nearest folder above the one it is given that holds a
`vercel.json`, `.vercel` or `.git`, if that `vercel.json` has services: given
a worktree's root, the main checkout. The script gives it `scripts/`.
`CLOUD_DEV_DEBUG=1` logs the folder it runs as `Running from project root:`;
in a worktree a second such line names the main checkout, where the CLI only
looks for a `vercel link`.

Where it differs from a deployment:

- `vercel dev` drops a redirect's query, so an old
  `/ui/console/claim?challenge_id=…` link arrives without its challenge; open
  `/console/claim?…` instead.
- `CLOUD_URL=http://localhost:3000 pnpm check:cloud` runs the deployment
  checks against it. Three fail by design: the redirect's query above; the
  docs' assets, which `next dev` serves without the deployment's immutable
  caching; and the schemas' headers, which `vercel dev` replaces with its own
  (`application/json`, revalidated on every request).
- Services is a beta of the Vercel CLI, and `vercel dev` changes from one
  major to the next. The script drives a `vercel` on `PATH` of the major it
  pins and otherwise runs the pinned version through npx; its first lines say
  which.

## Rotating the master key

The server re-wraps every project key to the current master key at startup
(`MigrateToLatestMasterKey`), as long as the key being rotated out is still
configured for decryption; with one master key configured there is nothing
to re-wrap and a start does not look. The re-wrap stays at startup and out
of the build: the deployment that serves until the new one is live knows
only the old key. The launcher renders both: the current key from
`MASTER_KEY_PEM_B64` and `MASTER_KEY_ID`, the previous one from
`MASTER_KEY_PREVIOUS_PEM_B64` and `MASTER_KEY_PREVIOUS_ID`.

1. `sh apps/cloud/setup-secrets.sh --force <environment>`: mints a new key,
   moves the old one to `~/.zitadel/cloud/<environment>/replaced-<time>/`
   and sets it as the previous key on Vercel. Store the new key in 1Password.
   The root admin is untouched; its password changes in the console.
2. Deploy: push, or redeploy the **current** deployment, never an older one,
   whose code may predate the schema. The first start re-wraps every project
   key; the launcher's log line names both keys.
3. Remove the previous key for that environment:
   `vercel env rm MASTER_KEY_PREVIOUS_PEM_B64 <environment> --yes`, the same
   for `MASTER_KEY_PREVIOUS_ID`. The next deployment runs on the new key only.

Before step 3, confirm the re-wrap finished. Each function instance re-wraps
once when it starts, keeps serving when that fails, and its
`master key migration done` line covers only its own scan; an instance of the
previous deployment, still encrypting with the old key, can wrap a project key
after it, and so can a request that reaches an old deployment by its own URL.
So once the new deployment serves all traffic, remove every older deployment,
the ones that still encrypt with the old key (`vercel remove
<old-deployment-url>`; not the new one, which only decrypts with it), and let
their in-flight requests finish. Deployment Protection is not enough: team
members and bypass tokens still reach a protected deployment. Removing one
also removes it as an Instant Rollback target, which knows only the old key
and could not read the re-wrapped project keys anyway
([Vercel](https://vercel.com/kb/guide/how-to-stop-traffic-to-an-old-deployment-on-vercel)).
Then redeploy once more and go on only when that deployment's runtime logs show
`master key migration done rewrapped=0` and no
`error during master key migration`. Redeploying without the previous key
before then leaves the keys it did not re-wrap unreadable.

Preview has a database per branch, and a scan covers only the database of the
deployment that ran it. Before removing the previous key from Preview, redeploy
every branch whose database you keep and check each the same way, or drop the
databases you do not need (`launcher drop-preview <branch>`, "Cleanup" above);
a branch left out loses its project keys on its next deployment.

The variables keep their `PEM_B64` names; they carry either key format. An
environment minted before master keys became AES-256 holds an RSA
`master-key.pem`, and its server logs a warning that a quantum computer
could break it. The rotation above moves it to AES: `--force` mints an AES
key and makes the RSA key the previous one. Rotate to AES only once no
deployment of a version from before AES master keys will be promoted or
rolled back to: such a version cannot read AES-wrapped keys. Keep the RSA key
in 1Password until every database backup taken before the re-wrap finished
has expired, since restoring one needs it; then delete it there and in
`replaced-<time>/`
([encryption keys](../operations/encryption-keys.md#rotating-from-an-rsa-master-key)).

## Starting an environment over

Dropping an environment's data is the migrations' role's job: it owns the
schema, and PlanetScale's `postgres` role is neither a superuser nor a
member of it, so neither the dashboard console nor `postgres` can drop what
the migrations created. Connect as the migrations' role, whose connection
string is in Vercel, and run `DROP SCHEMA zitadel_nextgen CASCADE;`; for a
preview, drop its database (Database, cleanup) and the next build recreates
it. Run `setup-secrets.sh --force --new-admin <environment>` if the key or
the root admin should change as well, then deploy the current deployment:
the build migrates the empty schema, seeds the platform project and imports
the root admin.

## Operating

- **Onboarding runs:** each signed-in person, and each CLI sign-up on its
  claim page, starts `provision-crm`, and `provision-billing` for a team
  without a Stripe customer. When the person signed up within the hour, the
  contact that `provision-crm` makes or takes over carries the sign-up's
  source in its `signup_*` properties (ADR 084 §3). Production's recorder
  makes a contact on every run, so a run is not a sign-up.
  Their steps return the HubSpot and Stripe calls they would make, which
  nothing sends yet: read them in Vercel → Observability → Workflows, a run, then Decrypt
  (permission to read the project's environment variables). From
  `apps/cloud-functions`, with the Vercel CLI linked:
  `npx workflow inspect runs --backend vercel --env preview --decrypt`, or
  `--env production`. The log lines start `hubspot (mock, not sent)` or
  `stripe (mock, not sent)`.
- **Sign-ups by source:** Web Analytics → Events → `signup_completed`, or
  with the Vercel CLI, grouping by `eventData/utm_source`, `eventData/page`
  (`claim` is the CLI) or `eventData/referrer_host`:
  `npx -y vercel@64.5.0 api "/v1/query/web-analytics/events/aggregate?projectId=cloud&teamId=team_IDtOs36TGPOejsKm40wr1p3C&since=<date>&until=<date>&by=eventData/utm_source&filter=eventName%20eq%20%27signup_completed%27"`.
  The browser sends it, so a blocker drops a sign-up as it drops page views;
  the contacts' `signup_*` count every sign-up that reached onboarding.
- **The OAuth authorization server** is on: the launcher defaults
  `NEXTGEN_OAUTH_ENABLED` to `true`, so an MCP client signs a person in at
  the platform project's issuer, `<public base>/oauth`, and a project's
  issuer answers once its release turns OAuth on
  ([ADR 082](../adrs/082-oauth-and-oidc-server.md),
  [ADR 092](../adrs/092-mcp-server.md)). The platform issuer answers on the
  public base only, so a client connects to the production domain, never to
  a deployment's own URL or a protected preview.
  - The issuer fetches a client's metadata document only from the hosts in
    `NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS`, which the launcher defaults to
    those of the MCP clients that publish one (`clientDocumentHosts` in
    [`cmd/cloud-launcher`](../../apps/api/cmd/cloud-launcher/main.go)). A
    client whose document lives elsewhere is refused before anything is
    fetched. Set the variable to narrow the list; the build's seeding
    deploys it as the platform project's `client_admission` policy.
  - To turn the server off, set `NEXTGEN_OAUTH_ENABLED` to `false` for the
    environment and redeploy: the seeding deploys the platform project
    without OAuth, and `/oauth/*` answers 404.
- **Logs:** Vercel runtime logs of the `server` function (JSON). The
  launcher's first line names the database host and database it serves
  from. A line's `request_id` is `req_` and Vercel's Request ID for the
  request (the launcher sets `server.request_id_header` to `x-vercel-id`),
  the one an error page and `X-Request-Id` quote: search for the part after
  `req_`. On a protected preview the response's `x-vercel-id` names an outer
  hop that Vercel does not log; search for `X-Request-Id`, without `req_`,
  instead. The project's log drain forwards these lines to Axiom's `vercel`
  dataset ([Observability](#observability-and-alerting)), together with
  the lines only Vercel writes, its request reports and the launcher's own
  errors. The server therefore exports no log records over OTLP on Vercel by
  default, or each would arrive twice; `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT`,
  or an explicit `NEXTGEN_INSTRUMENTATION_LOG_EXPORTER_TYPE`, turns that
  export on there. A drained line carries Vercel's request context,
  the client's IP address, location and user agent included, and Vercel's
  trace ID, which is the server's own since the server continues Vercel's
  trace. On Vercel the launcher turns on
  `instrumentation.log.errors.stack_trace`, so an `ERROR` line carries
  `error.stackTrace`, the stack where its error was raised, so a backend can
  group errors by it and link its frames to the commit on GitHub.
- **Errors:** Vercel tags every line of the Go function `info`, whatever
  stream it is written to and whatever its `level` field says, Vercel's own
  crash messages included, so the dashboard's level filter finds no error.
  Find a failed request by its status instead, then read its lines by its
  request ID (the `requests` source needs Vercel CLI 64 or newer):

  ```sh
  npx -y vercel@64.5.0 logs requests --scope team_IDtOs36TGPOejsKm40wr1p3C \
    --project cloud --environment production --since 24h --query 'httpStatus>=500'
  npx -y vercel@64.5.0 logs --scope team_IDtOs36TGPOejsKm40wr1p3C \
    --project cloud --since 24h --query 'requestId:"<request id>"'
  ```

  A server that fails to start shows up the same way: the request that
  started the instance answers 500, and its lines end with the launcher's
  error. The JSON line's `level` field, which a log backend reads, keeps each
  record's level, and its `version` field the commit the deployment was
  built from, as the server's spans carry it.

- **Memory:** a Vercel function's VM has no cgroup memory limit the server
  could read, so the launcher sets the Go memory limit (and `GOMEMLIMIT`) to 90% of the VM's memory,
  which is the function's; the password hashing budget follows from it.
  The server's start logs it as `Go memory limit set`. A `GOMEMLIMIT` on
  the project wins.

- **Traces and metrics:** the server exports them itself, over OTLP/HTTP,
  to the backend `OTEL_EXPORTER_OTLP_ENDPOINT` (or a signal's own endpoint)
  names; without one it exports nothing. The launcher sets
  the service name `zitadel.server`, exports spans every second and
  metrics every 10 seconds, cumulative unless
  `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE` says otherwise
  ([`cmd/cloud-launcher`](../../apps/api/cmd/cloud-launcher/main.go)). The
  server samples every request (`instrumentation.trace.fraction` 1). On
  Vercel (production and preview) the launcher also turns on
  `instrumentation.trace.trust_remote_spans`, so the server span continues
  the trace of Vercel's edge and nests under the Vercel spans a Trace Drain
  forwards, as a child of the edge's request span
  ([ADR 080](../adrs/080-incoming-trace-context.md)). A local run trusts no
  `traceparent`. Setting
  `NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS=false` on the project
  turns it off.
  - Vercel's edge continues a client's `traceparent` rather than replacing
    it (tested on a preview, December 2026): a client that sends one
    chooses the trace ID of the whole request, Vercel's spans and the
    server's. Its sampled flag costs nothing extra while every request is
    sampled. Lowering `fraction` needs the trust turned off first, or the
    client's sampled flag decides.
  - Vercel pauses an instance once no request is in flight, and an export
    it pauses in resumes with the next request, its deadline past, and is
    lost: a `WARN` line `telemetry error` with a timeout, about 4% of the
    server spans in December 2026. Holding the response for the export
    cost US and Asia requests 200 to 500 ms, so no response waits for
    telemetry: the launcher sets `instrumentation.idle_flush` to `1m`, and
    the request after one that left the server idle starts the export in
    the background, while it holds the instance. It also sets
    `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_BSP_EXPORT_TIMEOUT` and
    `OTEL_METRIC_EXPORT_TIMEOUT` to `60000` (ms), since the exporters
    would otherwise give up after 10 s of their own. `telemetry flush failed`
    is an export that failed or was paused past that minute;
    `NEXTGEN_INSTRUMENTATION_IDLE_FLUSH=0s` on the project leaves exports
    to the exporters' cadence. On SIGTERM the server flushes its
    exporters last, after the HTTP server and the database pool have shut
    down.
  - Preview and production export under the same service name; the
    launcher sets `deployment.environment.name` to `VERCEL_ENV`, which
    tells them apart.
  - The launcher sets the version telemetry carries
    (`instrumentation.service_version`) to the first 12 characters of the
    commit the deployment was built from, which spans and logs carry so a
    backend can compare deployments by it; the release stays in the
    logs. Metrics carry no `version`: one per commit made every preview
    deploy new custom-metric series of every instrument. Every
    signal also names the full commit and the repository, by which a
    backend links errors and spans to the source on GitHub.
  - While spans export, the launcher drops the request and statement
    duration histograms (`instrumentation.metric.drop`): a backend that
    bills per series pays about 16 series per route or statement for each,
    and the spans carry the same latency. Set `NEXTGEN_INSTRUMENTATION_METRIC_DROP` to change the
    list; set it empty to keep both.

- **Policy violations:** a browser's report of a Content-Security-Policy
  violation is a `WARN` line `content security policy violation` from the
  `server` function, naming the page, the directive and what it blocked.
  First-party code reports nothing. The docs' and the website's policies
  allow the script and the frame of Vercel's toolbar, which Vercel builds
  into their bundles.
- **Cold starts:** a Go instance boots in one to two seconds.
- **Concurrency:** an instance serves several requests at once on its one
  vCPU, the Go service included, although Vercel's Fluid docs name only
  Node.js and Python. A burst fills the warm instances first and starts
  only a few new ones, not one per request: 40 parallel password checks
  on a preview with at most 16 warm instances started 3, and the warm
  instances' handler time rose from about 0.3 s to a median of 0.7 s.
  To tell the two apart, take a request's request line (`GET /api/v1/livez 200 3ms`) log time minus
  its `duration`, and compare it with the edge arrival in its Vercel
  request ID (`<id>-<unix ms>-<hash>`): a gap of a second or more is a cold
  start, a long handler time is sharing.
- **Idle connections:** Vercel's proxy in the instance reuses its
  connections to the server, and an instance wakes from a pause with every
  idle timer expired, so the launcher has the server never close an idle
  connection (`server.idle_timeout` `0`). A `502` whose only line is
  `http: proxy error` is that proxy failing to reach the server; it sends a
  GET again by itself, never a POST.
- **Request audit events:** a request ends once its audit event is written,
  or two seconds later when the database does not answer
  (`events.request.flush_wait`): a write after the response would wait for
  the instance's next request, and be lost with an instance that gets none.
  The requests an instance has in flight together share the write.
  - An `ERROR` line `failed to flush request audit event batch` is a batch
    that was lost; its `first_error` is the cause.
  - A `WARN` line `request audit event batch was written by an attempt that
    reported a failure` lost nothing: the database had stored the batch and
    only its answer went missing.
- **Connections:** four per instance through PlanetScale's PgBouncer, which
  pools per database and role: on `preview` every preview database is a
  pool of its own, so the cluster's `max_connections` bounds how many
  previews can be busy at the same time. Raise it (Parameters tab, needs a
  restart) before raising the pool size.
  - The four are shared by every request in flight on the instance: a
    fifth that needs the database waits in the pgx pool for one to free
    up, so a burst shows as handler time rather than errors.
  - A bigger pool multiplies across instances against the same
    `max_connections`, and handler time alone does not say whether
    connection waits or the shared vCPU stretched it.
- **Event retention:** a function runs only while it serves a request, so
  the server's own hourly purge is off here. A Vercel Cron Job (`crons` in
  `vercel.json`) calls `/cron/events-retention` on the production deployment
  at 17 minutes past every hour, with `CRON_SECRET` as its bearer token, and
  the server deletes the audit events older than 30 days
  ([ADR 049](../adrs/049-events-api-retention-export.md#amendment-2026-10-27-who-starts-the-purge-and-as-which-role)).
  - Each run logs one line, `event retention: purged events` with the number
    it deleted or `event retention: purge failed` with the cause; a failed
    run answers 500. Settings → Cron Jobs lists the job: View Logs shows its
    runs, and Run starts one now.
  - Previews get no cron job. Start a run on one by hand with the preview's
    `CRON_SECRET` from 1Password and the bypass secret
    ([Checking a deployment by hand](#checking-a-deployment-by-hand)):

    ```sh
    curl -fsS -H "Authorization: Bearer $CRON_SECRET" \
      -H "x-vercel-protection-bypass: $VERCEL_AUTOMATION_BYPASS_SECRET" \
      https://cloud-….vercel.app/cron/events-retention
    ```

  - A run that takes longer than 4½ minutes is cancelled and deletes
    nothing, and so does every run after it. Delete the backlog in batches,
    connected as the server's role, until a batch deletes no row:

    ```sql
    DELETE FROM zitadel_nextgen.events WHERE (project_id, id) IN (
      SELECT project_id, id FROM zitadel_nextgen.events
      WHERE created_at < now() - interval '30 days' LIMIT 50000);
    ```
- **Webhook delivery:** for the same reason the server's delivery loop is
  off here (`events.webhooks.trigger_secret` is `CRON_SECRET`), and two things
  call `/cron/events-webhooks` in its place
  ([ADR 101](../adrs/101-project-webhooks.md) §4,
  [configuration](../quick-start/configuration.md#webhook-delivery)).
  - **The hourly round.** A second Vercel Cron Job calls the path at 47
    minutes past every hour, for every project. It delivers whatever a
    wake-up missed, and without `WEBHOOK_WAKE_SECRET` it is all that
    delivers. Each run logs `webhook shipper: round done` with the number of
    webhooks it looked at. Previews get no cron job; start a round by hand as
    for the purge above, on `/cron/events-webhooks`.
  - **The wake-up.** With `WEBHOOK_WAKE_SECRET` set, the server calls
    `/cloud/hooks/webhook-wake` when a request stored an event one of the
    project's enabled webhooks takes, and after a failed delivery with the
    time of the next attempt. The function publishes one message to the
    Vercel queue topic `webhook-wake`; the queue calls the consumer
    (`apps/cloud-functions/app/queues/webhook-wake/route.ts`, subscribed in
    `vercel.json`), which calls `/cron/events-webhooks?project_id=…` with
    `CRON_SECRET`.
    - A message is delivered when the second it arrived in is over, so an
      event reaches its webhook a second or two after it happened, and a
      burst in one project is one message a second: the queue drops a second
      message with the same key (`<project id>:<second>`).
    - The consumer acknowledges on the server's `200`. Anything else, or no
      answer, has the queue deliver the message again every 30 seconds, up
      to 20 times and for at most an hour past its delay. Then the hourly
      round is left to it.
    - Observability → Queues shows the topic, its backlog and its failed
      deliveries; the consumer's log names the server's status.
  - **Turning the wake-up on.** Add `WEBHOOK_WAKE_SECRET` to the environment
    and redeploy. No queue or topic is created by hand: the deployment
    declares the consumer, and the first message creates the topic. To turn
    it off, remove the variable and redeploy; messages still queued are
    delivered and do no harm.
  - **A lost wake-up** shows as a webhook whose event arrives late, at the
    project's next event or at 47 past the hour, never as a lost event: the
    events and each webhook's position are in the database. Look for
    `webhook shipper: wake hook failed` in the server's log (the function
    refused or did not answer within 2 seconds; the server then makes no
    call for 10 seconds), for `webhook wake: publishing … failed` in the
    function's (the queue refused), and for `cloud.not_live` in the
    function's answer (the functions' build has no `WEBHOOK_WAKE_SECRET`).
    A `401` there means the two services were built with different secrets:
    redeploy.
  - A webhook that keeps failing is the customer's endpoint, not the queue:
    its page in the console shows the last error, and the server disables it
    after 3 days.

- **Database metrics:** a Vercel Cron Job calls
  `/cloud/cron/planetscale-metrics` on the production deployment every
  minute. It lists every branch's Prometheus endpoint from PlanetScale's
  service discovery, scrapes each, and sends the series
  [`SELECTED`](../../apps/cloud-functions/src/planetscale-metrics.ts) names
  as OTLP metrics to `PLANETSCALE_METRICS_OTLP_ENDPOINT` (Axiom's
  `planetscale-metrics` dataset): one resource per branch, with
  `planetscale.database` and `planetscale.branch`, metric names and labels as
  PlanetScale's. One run covers every database, preview's included.
  - Gauges go as gauges, counters as cumulative sums: query them with
    `prom::rate`, which handles resets.
  - Each run answers with the branches it found and scraped and the points
    it sent; a branch that fails logs `planetscale metrics: <database>/<branch>: <cause>`.
    Start a run on a preview by hand as for event retention, at
    `/cloud/cron/planetscale-metrics`, with the PlanetScale variables set for
    preview.
- **Analytics:** the console reports page views and Web Vitals per route
  pattern (`/console/users/$userId`), the docs and the website per page,
  to the project's Analytics and Speed Insights tabs. Speed Insights samples
  by one variable per frontend, `CONSOLE_`, `DOCS_` and
  `WEBSITE_SPEED_INSIGHTS_SAMPLE_RATE`, read at build time, so a new rate
  takes a redeploy; `0` turns it off. Web Analytics has no sampling and counts
  every page view.
- **Signing in:** `/console/` with the environment's root admin from
  1Password (production and preview have different passwords). Anyone else
  registers through the console's sign-in page.
- **Turbo's remote cache:** the JavaScript services build through turbo and read and
  write the team's remote cache: the console, the schemas and the packages
  the docs and the website render. A preview restores main's entries and its
  own branch's, never another branch's, and writes only its own
  ([Vercel's cache policies](https://vercel.com/docs/monorepos/remote-caching#how-cache-policies-isolate-artifacts)),
  so a branch's first build restores from main's build every package it does
  not change. The docs' and the website's own builds never come from it:
  their keys hold the deployment's ID. The launcher build is `cache: false`
  everywhere; see [its task definition](../../apps/cloud/turbo.json) for the
  security and deployment-ordering reasons. Migration and deployment remain
  uncached.
  Each build's log shows `cache hit` or
  `cache miss` per task, and the deployment's Run Summary shows why a task
  missed. A build with a
  result that is wrong although its inputs are right (a broken or planted
  entry) is fixed by a team owner clearing the cache (team Settings → Build
  and Deployment → Remote Caching); a redeploy without the build cache
  skips the remote cache too.
- **Build cache:** Vercel restores a branch's archive before installation;
  a branch's first build starts from production's. The archive includes
  `node_modules`, Next.js caches and the Go caches configured in
  [vercel.json](../../vercel.json). All services use the root
  [`install:cloud` script](../../package.json). It removes the packages the
  lockfile no longer names (`modules-cache-max-age=0`): pnpm keeps them in
  `node_modules/.pnpm` for a week by default, so every archive would carry
  the versions a dependency update replaced. A package of a workspace project
  the install no longer selects stays; a redeploy without the build cache
  clears those too.

  Only production saves an archive. The Preview environment sets
  `VERCEL_FORCE_NO_BUILD_CACHE_UPLOAD=1`, so a preview restores production's
  archive and skips creating and uploading its own. That step runs after
  `Deployment completed` and took longer than the build itself, and Vercel
  bills it as build time. A preview's log ends with
  `VERCEL_FORCE_NO_BUILD_CACHE_UPLOAD is set so skipping build cache upload step`.
  Never set `VERCEL_FORCE_NO_BUILD_CACHE`: it skips the restore, not the
  upload. A CLI `vercel redeploy` also builds without the build cache and
  Turbo's remote cache.

  The archive must stay below Vercel's 5 GB limit, the same on every build
  machine type. [build-launcher.sh](../../apps/cloud/build-launcher.sh) bounds
  the Go caches and removes duplicate data while preserving the preset's
  toolchain. A successful deployment alone does not prove its cache was
  saved: check production's final log for `Uploading build cache [...]`, not
  `Build cache size ... exceeds limit`, and note the creation time. On the
  next build, check `Restored build cache` and the launcher's build duration.

## Observability and alerting

Every signal goes to Axiom, organization `zitadel-rsru` in the EU
(`eu-central-1`); Vercel's Observability tab, on its free tier, is the first
look and keeps a day ([ADR 100](../adrs/100-hosted-cloud-platform.md)).
Datasets, drains, dashboards and monitors are made by hand, in Axiom and in
the Vercel team's **Drains** settings; this section is their record.

| Dataset | Comes from |
|---|---|
| `zitadel-server-traces`, `zitadel-server-metrics`, `zitadel-server-logs` | the server over OTLP (the `OTEL_EXPORTER_OTLP_*` variables, production only), and Vercel's trace drain `axiom-traces` into the traces dataset; the three form the correlation group `zitadel server` |
| `vercel` | the log drain of the Axiom integration in Vercel's marketplace: functions, edge, static, build, firewall and external lines, production and preview |
| `vercel-speed-insights`, `vercel-web-analytics` | the drains `axiom-speed` and `axiom-web` |
| `planetscale-metrics` | the [database metrics](#operating) cron job |
| `ci-github-traces`, `ci-turbo-metrics` | GitHub Actions ([`ci-traces.yml`](../../.github/workflows/ci-traces.yml)) and Turborepo's run metrics, with the `AXIOM_CI_TOKEN` secret |

- **Ingest tokens** are kept in 1Password and scoped to the datasets they
  write; CI has a token of its own.
- **Server logs arrive twice in production:** as OTLP records in
  `zitadel-server-logs` and as drained lines in `vercel`. The dashboards read
  the traces and the drained lines; drop the OTLP logs endpoint once nothing
  reads `zitadel-server-logs`.
- **The `vercel` dataset carries the client's IP address, location and user
  agent** on each request line. Keep its retention the shortest of all
  datasets.
- **Sampling:** the trace drain sends every trace, production and preview,
  and the server samples every request. Sampling the drain alone would leave
  server spans without their edge parent.
- **Dashboards:** `nextgen: Service health` (every production monitor, an
  Environment filter on top), `nextgen: API`, `nextgen: Database`,
  `nextgen: Background work` and `nextgen: CI`. Each filter must be saved
  with `"active": true`, or it renders as an empty grey bar.
- **Monitors** watch production only. Their names start with `[P1]`, `[P2]`
  or `[P3]`, and labels name the component and source.
- **Alerting:** no monitor notifies anyone yet. Before one does:
  - pick the few monitors that page (users cannot sign in, the API errors,
    the database is unreachable, telemetry stopped arriving) and point them
    at incident.io's Axiom notifier; the rest post to one Slack channel
    through Axiom's Slack notifier;
  - add a "no data" monitor per source, since a broken drain or exporter is
    otherwise silent;
  - add one probe from outside Vercel, of `/readyz` and the platform
    issuer's discovery document, because a Vercel outage stops the signals
    that would report it.
- **Cost:** Axiom bills ingest per GB past the plan's allowance, Vercel each
  drain per GB. An Axiom monitor on ingest volume per dataset, and Vercel's
  spend notifications, catch a runaway source. Never let a spend limit pause
  production: that takes every customer's sign-in down.
- **Errors:** an `ERROR` line is the error, with its stack
  (`error.stackTrace`), the commit and the trace. Group them in Axiom by
  message and stack; there is no separate error tracker.

## Backups and restore

PlanetScale backs up each branch on a schedule (every 12 hours by default)
and keeps the write-ahead log in between, so a branch restores to any point
from its oldest backup to five minutes ago
([backups](https://planetscale.com/docs/postgres/backups),
[point-in-time recovery](https://planetscale.com/docs/postgres/backups/point-in-time-recovery)).

- **A restore makes a new branch;** it never rewrites the running one. The
  roles come along with new passwords, so `CLOUD_DATABASE_URL` and
  `CLOUD_MIGRATOR_DATABASE_URL` need the new branch's values before a
  redeploy serves from it.
- **The data needs its master key:** the project keys in the database are
  wrapped with the environment's master key, so a restore is useless without
  the key that was current when the backup was taken. Keep each master key that a retained
  backup still needs, in 1Password and in an offline copy
  ([Rotating the master key](#rotating-the-master-key)).
- **Drill:** once a quarter, restore production to a point an hour back
  into a new branch, connect to it with `psql`, count the rows of a few
  tables, time the whole run, and delete the branch. Write the date and the
  time it took here.
- **Previews** have no restore story: a preview's database is rebuilt by its
  next build.

## Later: read replicas in other regions

- PlanetScale Postgres adds read replicas in other regions of the same
  cloud provider, asynchronous, with a host of their own.
- The server has no read/write split yet; reads in another region need one
  before a replica helps.
- The server's region is its service's `functions` entry, keyed by its
  `entrypoint` path; Vercel ignores a key that does not match it
  ([zitadel/nextgen#1871](https://github.com/zitadel/nextgen/pull/1871)).
  `TestVercelJSONKeepsTheServerInFrankfurt` holds the two together.
- Writes stay in Frankfurt. Nothing in this setup has to change to add a
  read path later.

## Go import path

The Go client module is `go.zitadel.com/zitadel/v5` ([`packages/go`](../../packages/go)).
`go get`, proxy.golang.org and pkg.go.dev resolve it by fetching
`https://go.zitadel.com/<import path>?go-get=1` and reading the page's
`go-import` meta: `go.zitadel.com/zitadel/v5 git https://github.com/zitadel/zitadel packages/go`,
the module path, its repository and its directory there (the fourth field needs
Go 1.25+). The repository is `zitadel/zitadel`, where the module ships after the
planned repository migration, not `zitadel/nextgen`.

Any path under the module may be asked for, so the `go-import` service answers
every path on the host with its one page
([`apps/cloud/go-import/public/index.html`](../../apps/cloud/go-import/public/index.html)):
the first top-level rewrite in `vercel.json` routes every request with host
`go.zitadel.com` to the service, ahead of the catch-all that sends everything
else to the website, and the service's own rewrite maps every path to
`index.html`. A launcher test (`apps/api/cmd/cloud-launcher`) holds the page's
prefix to the `module` line of `packages/go/go.mod`, its directory to
`packages/go`, and the host rewrite ahead of the catch-all.

What the repository cannot do: add `go.zitadel.com` as a domain of the Vercel
project (Settings → Domains) and point its DNS at Vercel (a `CNAME` to
`cname.vercel-dns.com`, or the `A` record Vercel shows for an apex). Until then
the rewrite never matches. Before adding it, set `NEXTGEN_SERVER_PUBLIC_BASE`
to `https://preview.zitadel.com` for Production and deploy: `go.zitadel.com`
is the shorter domain, so it would otherwise become the public base
([Layout](#layout)), and the console's sign-in and the claim links would land
on the go-import page. Attach the domain only once `packages/go` is in
`zitadel/zitadel` and a `packages/go/v5.x.y` tag exists there: the page names
that repository, so until then the curl check below passes while
`go get go.zitadel.com/zitadel/v5` fails, as `go` finds no module at the
named place. Once the domain is attached, check it with
`curl -s 'https://go.zitadel.com/zitadel/v5/api?go-get=1' | grep go-import`.
