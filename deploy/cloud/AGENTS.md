# Agent Instructions — `deploy/cloud`

The hosted cloud on Google Cloud. [`base/`](base/README.md) is the OpenTofu
for what the environments share (registries, GitHub's identities) and for
previews; [`environment/`](environment/README.md) is staging's and
production's, one definition applied to each; [`release/`](release/README.md)
takes a component to either; `image/` and `web/` build the images. The cloud
runs on Vercel
([runbook](../../docs/runbooks/cloud.md)); nothing here signs in to Google
until the repository variable `GOOGLE_CLOUD` is `on`
([turning it on](base/README.md#turning-it-on)), and production also needs
`CLOUD_PRODUCTION`. These rules also cover the
workflows that run this tree: `.github/workflows/cloud-*.yml`, `infra.yml`
and `.github/actions/cloud-images/`.

## Changing what runs

- Change staging and production only through a merged pull request: a release
  file (`<env>/release.yaml`) or an OpenTofu change that `infra.yml` applies.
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
  ([migrations](../../docs/runbooks/cloud.md#migrations)).

## Infrastructure (`base/`, `environment/`)

- Keep secret values, grants for one person, customer names and addresses
  out of both roots and their states; `base/set-secrets.sh` sets the secrets.
- Leave Cloud Run services and image versions to the deploy workflows, and
  customers' hostnames and certificates to the running cloud
  ([projects' hostnames](environment/README.md#projects-hostnames)).
- Put what differs between staging and production in
  `environment/environments.tf` or `<env>/env.sh`, nowhere else.
- Run each service and job as its own identity, and give it only the secrets
  it reads (`environment/project.tf`).
- Bind a new GitHub identity in `github.tf` to the repository id, one
  workflow on `main` and its GitHub environment. Only preview's deployer
  takes any branch; it reaches the `cloud` registry and the preview project.
- Regenerate `environment/routes.json` after a `vercel.json` change:
  `go test ./cmd/cloud-router -update` in `apps/api`.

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
tofu fmt -check -recursive deploy/cloud
tofu -chdir=deploy/cloud/base init -backend=false && tofu -chdir=deploy/cloud/base validate
tofu -chdir=deploy/cloud/environment init -backend=false && tofu -chdir=deploy/cloud/environment test
```

With `GOOGLE_CLOUD` on, a pull request runs `cloud-preview.yml`, which uses `cloud-images` too, but
`cloud-staging.yml`, `cloud-promote.yml` and `cloud-production.yml` first
run after the merge: read a change to them twice.
