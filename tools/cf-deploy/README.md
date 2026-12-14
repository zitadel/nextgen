# Cloudflare deployment

[cloudflare.yml](../../.github/workflows/cloudflare.yml) publishes four Workers
per environment. The gateway keeps a single public origin at
`https://<worker>.<CF_SUBDOMAIN>.workers.dev`. The other three Workers accept
requests through private service bindings. Find the website, docs, console
and API links in the GitHub run summary.

| GitHub environment | Repository variable to set to `true` | Trigger | Worker |
| --- | --- | --- | --- |
| `cloudflare-preview` | `CF_PREVIEWS_ENABLED` | Open, reopen or push to a trusted PR | `nextgen-cf-pr-<number>` |
| `cloudflare-qa` | `CF_QA_ENABLED` | Push to `main` | `nextgen-cf-qa` |
| `cloudflare-production` | `CF_PRODUCTION_ENABLED` | Manually run the workflow on `main` with an exact release version or tag | `nextgen-cf-production` |

All switches default off. These control the Cloudflare trial only. Vercel
still deploys `main` to **`preview.zitadel.com`**, its current production
domain. Custom domains, business functions,
cron delivery and external telemetry are outside this trial.
The production target is a protected release of this subset. Keep it off
until the team is ready for that scope. There is no automatic traffic switch
or zero-downtime guarantee.

## What a request runs

| Worker (relative to the name above) | Traffic | Resources |
| --- | --- | --- |
| Gateway | Every request, HTTPS redirects, preview expiration, shared security headers | `PUBLIC`, `CONSOLE` and `API` service bindings |
| `-public` | Website, changelog, docs, schemas, search, MCP and feedback | Static assets, per-page script hashes and vinext |
| `-console` | `/console/`, its client-side routes and assets | Console static assets with the console CSP |
| `-api` | `/console/runtime.json`, Go endpoints, sign-in and readiness | EU Durable Object, on-demand Go Container and runtime secrets |

The gateway drops credentials on requests to both frontend Workers. Only
the API Worker requests placement near Frankfurt. Each Go deployment starts
a fresh Durable Object and the previous Container idles out after three
minutes. All three backing Workers have workers.dev and preview URLs disabled.

- Export both Next apps in disposable copies. The public Worker serves the
  exports under their original paths and handles Markdown negotiation, moved
  pages and both 404s. Only the three docs API routes run vinext. Feedback is
  validated and discarded. The preview omits Vercel analytics.
- The PR console includes the cloud add-on's Billing and Support preview
  states. Authentication uses Go directly. Vercel BotID, provisioning,
  sign-up and email screens that require cloud functions stay out.
- Each service has its own version history and metrics. Inspect
  `X-Nextgen-Service` and `X-Nextgen-Service-Release` alongside the gateway's
  `X-Nextgen-Release` to distinguish a stale service from a stale gateway.
- Pushes rebuild all four units so the preview lease and database role
  refresh together. Publish the private Workers first, then the gateway.
  This order ensures the bindings exist on first deploy. During updates
  the previous gateway can see newly deployed services. Keep their routes
  compatible and rerun the same revision if a deployment fails partway.
  Cleanup removes the gateway before the three backing Workers.

## Enable previews first

1. Run the controller and cleanup scripts from the default branch. To
   test the introducing PR before merge, set the preview environment
   variable `CF_PREVIEW_BOOTSTRAP_SHA` to a reviewed full commit SHA.
   It applies only when the default branch lacks the controller. Remove it
   after merge. The scheduled sweep runs only from the default branch.
   The PR supplies the apps and Go binary. A same-repo
   PR by a member, owner or collaborator runs trusted code, including
   migrations. Never run unreviewed outside contributions by copying them
   to a trusted branch. Forks, bots, release automation and merge queue
   test branches do not deploy.
2. Use a dedicated preview Cloudflare account on Workers Paid with a
   registered `workers.dev` subdomain and Containers enabled. Before enabling
   the job, configure [Cloudflare Access](https://developers.cloudflare.com/workers/configuration/cloudflare-access/)
   for the preview hostnames, including ordinary deployments. These are
   full Worker deployments. On a shared account target only
   `nextgen-cf-pr-*.<CF_SUBDOMAIN>.workers.dev` and verify enforcement
   on a test host before connecting the database. Restrict people to the
   team and give the CI service token a Service Auth policy.
   An account-wide change affects
   every Worker there. Avoid applying it to an unrelated shared account.
3. Create the GitHub preview environment. Allow only
   [`refs/pull/*/merge` and `main`](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments#deployment-branches-and-tags)
   for PR events and scheduled cleanup. Set the variables and secrets below
   **on that environment**. Keep QA and production credentials separate.
   Scope the Cloudflare deploy token to the preview account with Account
   Settings Read, Workers Scripts Write and Workers Containers Write.
   Record the expiry of the deploy, Access and PlanetScale tokens. Rotate
   them before expiry so cleanup can still run.
4. For initial setup, set the repository variable `CF_PREVIEWS_ENABLED`
   to `validate` for a build and read-only checks on trusted PRs. A test
   Worker on the PR hostname serving `/console/` allows the job to check
   Access. Validation skips deployment and cleanup. Set the variable to
   `true` and open or update a trusted PR to start deploying.
   Check the run summary, sign in, push again and confirm the same URL and
   data. Close the PR and check the cleanup job. Test a second PR to
   verify isolation. The action requires Linux amd64, Docker, the PostgreSQL
   client, GitHub CLI and the checked-in pnpm lockfile.

### Settings shared by each environment

| Key | Type | Value |
| --- | --- | --- |
| `CF_SUBDOMAIN` | Variable | Only the account's subdomain label, without `.workers.dev` |
| `CLOUDFLARE_ACCOUNT_ID` | Variable | Target account |
| `CLOUDFLARE_API_TOKEN` | Secret | Deployment token |
| `CF_ACCESS_CLIENT_ID`, `CF_ACCESS_CLIENT_SECRET` | Secrets | Access service token for the smoke tests |
| `CF_BOOTSTRAP_ADMIN_USER_JSON_B64` | Secret | Base64 bootstrap document for `user_platformadmin` |

Use [admin-document.mjs](../../apps/cloud/admin-document.mjs) with its
default user ID in a private directory outside the checkout. Store the
login item in the team's password manager. Encode only `admin-user.json`
for the seed step. Each environment needs its own admin. Numbered PRs share
the preview test login, so use synthetic data and a preview-only password.
No admin document is shipped to the running Worker.

### Public preview exception

By default, deployment checks require Cloudflare Access. If an operator
configures an exact-host Access exception for one PR, set the
`cloudflare-preview` environment variable `CF_PUBLIC_PREVIEW_HOST` to
that hostname without a scheme or path. This setting only changes checks.
They omit service credentials, load the public console and verify that the
API still requires a ZITADEL session. Wildcards, QA and production never
match. Remove the Access exception and variable together to restore the
default checks. PR cleanup removes the Workers but does not manage Access
rules. An exception left in place also applies if the PR reopens.

### Preview-only secrets

- `CLOUD_PREVIEW_MIGRATOR_DATABASE_URL` is the existing repository secret
  for the direct `postgres` base database on PlanetScale `zitadel/preview/main`.
  Use the same cluster as the [nightly sweep](../../.github/workflows/preview-cleanup.yml).
- `PLANETSCALE_SERVICE_TOKEN_ID` and `PLANETSCALE_SERVICE_TOKEN` are used
  by the pinned PlanetScale CLI. Scope the token to the **preview** cluster
  only. Its `main` is a production branch in PlanetScale terminology.
  Use `read_branch` for listing roles and
  [`connect_production_branch` and `delete_production_branch_password`](https://planetscale.com/blog/one-postgres-cluster-many-apps)
  for creating and deleting roles. Those permissions cover the whole
  preview cluster. The workflow grants a temporary application
  role DML in one preview database. Its lifetime is 73 hours, allowing one
  extra hour for cleanup. A new push gets a new role.
- `CF_PREVIEW_KEY_SEED` is a random 32-byte value encoded as base64. Generate
  once, for example with `openssl rand -base64 32` piped directly to the
  secret store. Keep it stable. The launcher gets an AES key derived for
  its own PR. Changing the seed makes existing preview data unreadable.

### Stable environment secrets

Set `CF_MIGRATOR_DATABASE_URL` (direct, 5432), `CF_DATABASE_URL`
(PgBouncer, 6432) and `CF_MASTER_KEY_PEM_B64` independently for QA and
production. Use distinct pre-provisioned databases and roles. Both URLs
in each pair must point to the same PlanetScale host and database. The
launcher uses its fixed-database mode for both environments. Follow the
[cloud runbook](../../docs/runbooks/cloud.md#one-time-setup) for master key
material, seed privileges and rotation planning. Use a new key per target
and preserve it across releases. Verify compatibility before deploying a
tag that predates the current key format.

Restrict QA and production GitHub environments to `main`. Require a production
reviewer. In **Actions → Cloudflare deployment → Run workflow** choose
`main` and supply the release (for example `0.10.0` or `v0.10.0`). The workflow
resolves an existing tag to its commit, checks ancestry and the server
package version, then checks the tag again before migrating. Pushing a tag,
publishing a release or merging a PR cannot start this production job.

## Lifecycle and recovery

- For a preview that already owns a Container on its gateway, set the
  environment variable `CF_PREVIEW_KEEP_NAMESPACE` to that exact gateway
  name before switching. It preserves the idle class without a binding
  until normal cleanup. New gateways leave this unset.

- PR push renews the 72-hour lease. Expiry starts when the release is staged.
  The Worker returns 410 after expiry. The hourly sweep at minute 37 UTC
  deletes expired resources even if the PR is still open. Closing a PR
  triggers earlier cleanup. Reopening or pushing after deletion starts empty.
- The reserved names include `nextgen-cf-pr-<number>` and its `-public`,
  `-console` and `-api` services (also the legacy `-docs` service), `ng_cf_pr_<number>_`
  for roles and `cf:pr:<number>` for the launcher's logical database ref.
  Keep these exclusive to the workflow. It never deletes the PlanetScale
  branch or cluster. The separate CF-1 and CF-2 trials remain manual.
- Deployment and cleanup share a per-PR lock. An expired cleanup rechecks
  the current deployment time, and a close cleanup verifies the PR is still
  closed. Registry tags remain until last for retry. Inspect failed jobs,
  rerun a failed close job or wait for the next scheduled sweep. Turning
  off the preview switch also stops scheduled cleanup. Retire previews first.
- A failed smoke test can leave the new Worker active. Check the active
  release ID and the Worker and Container logs. Redeploy a known good
  compatible release for production or revert the source for QA. Database
  changes survive a rollback. Use backward-compatible migrations and seeds.
  Monitor registry storage, including previous stable release images.
- The [hosted cloud](../../docs/design/cloud/architecture.md) has additional services.

## Local checks

Run `pnpm exec turbo run test --filter=@zitadel/cf-deploy` and
`actionlint .github/workflows/cloudflare.yml .github/workflows/preview-cleanup.yml`.
With Docker and dependencies installed, the following performs a local
build and Cloudflare dry run. It uses no deployment secrets.

```sh
SOURCE="$PWD" TARGET=preview PR=123 CF_SUBDOMAIN=example \
  GITHUB_RUN_ID=1001 GITHUB_RUN_ATTEMPT=1 bash tools/cf-deploy/build.sh
```

Append `public`, `console` or `api` to the command for a single private
Worker build and dry run. Each has a separate `dist/<unit>/.cloudflare/output`.
A partial build invalidates the local full-release manifest. The gateway
and preview lifetime only roll forward on the full deployment.
