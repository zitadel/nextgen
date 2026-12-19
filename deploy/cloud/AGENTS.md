# Agent Instructions — `deploy/cloud`

The hosted cloud on Google Cloud. [`base/`](base/README.md) is the OpenTofu
for the projects, identities, registries, databases and load balancer;
[`release/`](release/README.md) takes a component to staging or production;
`image/` and `web/` build the images. Vercel still serves `zitadel.ai`:
Google runs the previews and staging, and production stays off until the
repository variable `CLOUD_PRODUCTION` is `on`. These rules also cover the
workflows that run this tree: `.github/workflows/cloud-*.yml`, `infra.yml`
and `.github/actions/cloud-images/`.

## Changing what runs

- Change staging and production only through a merged pull request: a release
  file (`<env>/release.yaml`) or a `base/` change that `infra.yml` applies.
  Never `gcloud run deploy`, `gcloud run services update` or `tofu apply`
  against them by hand.
- Name a `commit` (all 40 hex digits, on `main`) or a `version` for every
  component in `production/release.yaml`, with `source.run`; let
  `cloud-promote.yml` write it.
- Roll back by revert or by pinning the older commit
  ([rollback](release/README.md#rollback)).
- Expect a change to `release/services/` or `release/release-job.yaml` to take
  effect with each component's next release: it renders at the component's
  own commit. Per-environment values go in `<env>/env.sh`.
- Never edit a migration on `main`; mark a contract step
  ([migrations](release/README.md#migrations)).

## Infrastructure (`base/`)

- Keep secret values, grants for one person, customer names and addresses
  out of `base/` and its state; `base/set-secrets.sh` sets the secrets.
- Leave Cloud Run services and image versions to the deploy workflows.
- Bind a new GitHub identity in `github.tf` to the repository id, one
  workflow on `main` and its GitHub environment. Only preview's deployer
  takes any branch; it reaches the `cloud` registry and the preview project.
- Regenerate `base/staging-routes.json` after a `vercel.json` change:
  `go test ./cmd/cloud-router -update` in `apps/api`.
- Point `cells-trial/` only at the preview project; it is a sandbox for the
  cells try-out with local state ([README](cells-trial/README.md)).

## Workflows

- Keep `permissions: {}` at the top and grant `id-token: write` only to a
  job that signs in to Google.
- Pass `${{ }}` values into `run:` through `env:`, never inline.
- Pin third-party actions to a commit SHA.
- Put build steps that preview and staging share in
  `.github/actions/cloud-images/`.
- Build staging's images without Turbo's remote cache: what deploys comes
  from `main`'s own build.

## Checks

```sh
deploy/cloud/release/test.sh                 # templates and deploy.sh, against stand-in gcloud and curl
DRY_RUN=1 PLACEHOLDER_IMAGES=1 OUT_DIR=/tmp/release deploy/cloud/release/deploy.sh staging
node scripts/check-migrations.mjs --base origin/main
cd deploy/cloud/base && tofu fmt -check -recursive && tofu init -backend=false && tofu validate
```

A pull request runs `cloud-preview.yml`, which uses `cloud-images` too, but
`cloud-staging.yml`, `cloud-promote.yml` and `cloud-production.yml` first
run after the merge: read a change to them twice.
