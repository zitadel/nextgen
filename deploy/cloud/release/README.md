# Releases of the hosted cloud on Google Cloud

What an environment runs is a **release**: one image digest per component.
Staging follows `main`; production runs the release in
[`../production/release.yaml`](../production/release.yaml), which changes only
through a pull request. Both deploy with [`deploy.sh`](deploy.sh).

```yaml
schema: 1
source:
  run: https://github.com/zitadel/nextgen/actions/runs/<id>  # the staging run that built and ran it
  commit: <sha>                                            # the commit it was built from
components:
  server:          { image: europe-west3-docker.pkg.dev/zitadel-cloud-infra/release/server@sha256:..., commit: <sha> }
  cloud-functions: { image: .../cloud-functions@sha256:..., commit: <sha> }
  docs:            { image: .../docs@sha256:..., commit: <sha> }
  website:         { image: .../website@sha256:..., commit: <sha> }
```

- The digest is what deploys: tags and branch names move, a digest does not.
  `commit` is for people and labels.
- Only `main`'s builds are in the `release` registry
  ([`release.tf`](../base/release.tf)); production refuses any other.
- The services' shape is [`services/`](services/) and
  [`release-job.yaml`](release-job.yaml), with each environment's values in
  `../<env>/env.sh`. Production takes the templates of the release's commit,
  the ones staging ran those images with.

## The flow

1. **Staging.** Every push to `main` builds the images
   ([`cloud-staging.yml`](../../../.github/workflows/cloud-staging.yml)),
   writes the release, deploys it, checks staging and keeps the release as
   the run's `release` artifact.
2. **Promote.** Run
   [`cloud-promote.yml`](../../../.github/workflows/cloud-promote.yml) (blank
   for `main`'s newest green staging run). It writes the release into
   `production/release.yaml` on a `promote/<run>` branch and links the pull
   request; its description lists the commits and the migrations it brings,
   contract steps marked.
3. **Production.** Merging the pull request runs
   [`cloud-production.yml`](../../../.github/workflows/cloud-production.yml)
   after the `production` environment's reviewer approves.

## What a deploy does

[`deploy.sh`](deploy.sh), in order, stopping at the first failure:

1. **Release job**, when the server's image changes: the Cloud Run job
   `release` runs `migrate`, then `seed`, with the new server image, while
   the previous server keeps serving. If it fails, nothing has rolled.
2. **Services**, server first, then `cloud-functions`, `docs`, `website`.
   Only a service whose rendered spec changed rolls. Cloud Run keeps the
   previous revision serving until the new one passes its startup probe,
   and the server's start fails on a database without its migrations
   (`--require-schema`).
3. **Check**: each service serves the release's image, with all traffic on
   its latest revision.

The serving containers never migrate: scaling out or a restart runs no DDL.
Previews still migrate on start (`CLOUD_MIGRATE_ON_START=1`).

## Migrations

The release job migrates while the previous server serves, so every
Postgres migration must keep that server working and must not stall it.
`node scripts/check-migrations.mjs --base <commit>` checks a change, and CI
runs it on every pull request and merge group.

- **Never edit a migration that is on `main`.** Staging and production never
  run it again. Add a new one.
- **Expand, then contract.** Add tables, columns (nullable or with a constant
  default), indexes. Dropping, renaming or retyping what the server reads is
  a contract step: it ships only once production runs code that no longer
  uses it, and its file says why with `-- contract: <reason>`. The
  promotion pull request marks it.
- **Fail fast instead of blocking.** `ALTER TABLE` on an existing table starts
  with `SET LOCAL lock_timeout = '5s'` (`SET` in a `NO TRANSACTION`
  migration): behind a long transaction the migration fails, and the deploy
  stops with nothing rolled, instead of queueing every query behind it. Run
  the deploy again later.
- **No long locks.** Build an index on an existing table `CONCURRENTLY` in a
  `-- +goose NO TRANSACTION` migration. Add a constraint `NOT VALID`, and
  `VALIDATE CONSTRAINT` in a later one; for `NOT NULL`, validate a
  `CHECK (col IS NOT NULL)` first. No volatile defaults that rewrite a table,
  and no backfills: fill a column in batches from a job. A deliberate
  exception, such as a table with a handful of rows, says why with
  `-- locks: <reason>`.

Seeding follows the same rule: the previous server reads what the release
job seeded.

## Rollback

- **By revert.** Revert the promotion pull request. The deploy sees a
  release older than the server production runs and skips the release job:
  the older server serves on the newer schema, which the rules above keep
  it able to do. Going back further than one release means a point-in-time
  restore of the database.
- **In an emergency**, before git catches up:
  `gcloud run services update-traffic <service> --to-revisions=<revision>=100`.
  Then revert in git; the next deploy moves all traffic back to the latest
  revision.

## By hand

```sh
# Render only, into OUT_DIR:
DRY_RUN=1 OUT_DIR=/tmp/release deploy/cloud/release/deploy.sh staging release.yaml

# Deploy to staging (gcloud signed in as someone who may deploy there):
deploy/cloud/release/deploy.sh staging release.yaml

# Try a pull request's images on staging: allow its registry, and let the
# launcher change the database from that branch.
RELEASE_REGISTRY= CLOUD_PRODUCTION_BRANCH=<branch> deploy/cloud/release/deploy.sh staging release.yaml
```

`RELEASE_JOB=always` runs the release job although the server's image stays;
`RELEASE_JOB=skip` leaves it out. It needs
[mikefarah yq](https://github.com/mikefarah/yq) v4, which GitHub's runners
have.
