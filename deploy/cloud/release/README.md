# Releases of the hosted cloud on Google Cloud

Each environment has a **release file** in git that says what each component
runs: [`../staging/release.yaml`](../staging/release.yaml) and
[`../production/release.yaml`](../production/release.yaml). Both deploy with
[`deploy.sh`](deploy.sh), the same way.

```yaml
schema: 2
source:
  run: 123456789         # the cloud-staging run that deployed the pinned commits
components:
  server:          { commit: 4f1c...40 hex }  # a commit on main
  cloud-functions: { version: 0.10.0 }        # a release: the tag v0.10.0
  docs:            { branch: main }           # what staging runs for it
  website:         { branch: main }
```

- Every component names exactly one of `branch` (only `main`), `commit` (all
  40 hex digits) or `version`. Each resolves to a commit on `main`.
- Only `main`'s builds are released, one build per commit: the staging
  workflow tags every image `main-<commit>` in the `release` registry
  ([`release.tf`](../base/release.tf)), and a deploy takes the image of
  that tag, by digest. A commit whose build never finished cannot deploy.
- Staging follows `main` for everything. To hold a component on staging,
  name a commit instead, and put `branch: main` back after.
- Production pins commits; a component may follow `main` instead (the
  website, say). It then runs what staging's newest green run deployed for
  that component, so a build held on staging is held here too.
  [`cloud-promote.yml`](../../../.github/workflows/cloud-promote.yml)
  writes the pins as commits, keeping what follows a branch. A pin written
  by hand names the staging run that deployed it in `source.run`.
- A deploy writes what it resolved, each component's commit and image
  digest, to its **record**, kept as the run's `release` artifact for 90
  days. The record is what was deployed; the file is what should be.
- The services' shape is [`services/`](services/) and
  [`release-job.yaml`](release-job.yaml) at each component's own commit,
  the shape its images were built and staged with, with each environment's
  values in `../<env>/env.sh`. The release job takes the server's.

## The flow

1. **Staging.** Every push to `main` builds and tags the images
   ([`cloud-staging.yml`](../../../.github/workflows/cloud-staging.yml)), then
   deploys staging's release file and keeps the record. A newer push cancels
   an older build, and only `main`'s newest commit deploys.
2. **Promote.** Run [`cloud-promote.yml`](../../../.github/workflows/cloud-promote.yml)
   from `main` (run id blank for `main`'s newest green staging run). It writes
   that run's commits into `production/release.yaml` on a
   `promote/<staging run>-<n>` branch and links the pull request; its
   description lists the components and the migrations, and it refuses a
   contract step production is not ready for.
3. **Check.** [`cloud-release-check.yml`](../../../.github/workflows/cloud-release-check.yml)
   checks the pull request: the file resolves, it names the staging run
   that deployed its pins and pins what that run deployed, and the
   migrations keep the running server working.
4. **Production.** Merging runs
   [`cloud-production.yml`](../../../.github/workflows/cloud-production.yml)
   after the `production` environment's reviewer approves. A component that
   follows `main` also deploys after a green staging run that changed it,
   which asks the reviewer each time.

## What a deploy does

[`deploy.sh`](deploy.sh), in order, stopping at the first failure:

1. **Resolve** the file to commits and image digests, and write the record.
2. **Render** each component's templates with the environment's values.
   Labels, spans, metrics and logs carry the component's commit.
3. **Rollback or release.** A server older than the one running is a
   rollback (below).
4. **Release job**, when the server's image or the job changes and it is no
   rollback. First it compares the migrations with the server that runs
   now, read from Cloud Run: a contract step that server is not ready for
   stops the deploy (staging only warns). Then the Cloud Run job `release`
   runs `migrate`, then `seed`, with the new server image, while the
   previous server keeps serving, and the deploy checks the environment,
   the old release on the new schema. If any of this fails, nothing has
   rolled. An environment's first deploy has no server to check yet.
5. **Keep**: production tags every pinned image `prod-<commit>`, which the
   registry keeps however old it gets. A component that follows `main` is
   not tagged: the registry's own rules keep its recent builds.
6. **Services**, server first, then `cloud-functions`, `docs` and `website`
   side by side. A service whose spec is unchanged and healthy stays. Cloud
   Run keeps the previous revision serving until the new one passes its
   startup probe, and the server's start fails on a database without its
   migrations (`--require-schema`).
7. **Check**: each service serves its image, with all traffic on its latest
   revision, and the environment answers.

The serving containers never migrate: scaling out or a restart runs no DDL.
Previews still migrate on start (`CLOUD_MIGRATE_ON_START=1`).

## Migrations

The release job migrates while the previous server serves, so every
Postgres migration must keep that server working and must not stall it.
`node scripts/check-migrations.mjs --base <commit>` checks a change, and CI
runs it on every pull request and merge group.

- **Never edit a migration that is on `main`.** Staging and production never
  run it again. Add a new one, numbered after every one on `main`.
- **Expand, then contract.** Add tables, columns (nullable or with a constant
  default), indexes. Dropping, renaming, retyping or emptying what the server
  reads, or a `NOT NULL` column it does not write, is a contract step: it
  ships only once production runs code that no longer uses the old shape.
  Its file names that code's commit on `main`:
  `-- contract: unused since <commit> <why>`. Promotion and the release
  check refuse it until production's server contains that commit, and so
  does the deploy, against the server that really runs. Staging's deploy
  only warns: a newer push can cancel the build of the commit in between.
- **Fail fast instead of blocking.** A migration that alters an existing
  table starts with `SET LOCAL lock_timeout = '5s'` (`SET` in a
  `NO TRANSACTION` migration): behind a long transaction the migration fails,
  and the deploy stops with nothing rolled, instead of queueing every query
  behind it. Run the deploy again later.
- **No long locks.** Build an index on an existing table `CONCURRENTLY` in a
  `-- +goose NO TRANSACTION` migration. Add a constraint `NOT VALID`, and
  `VALIDATE CONSTRAINT` in a later one; add `UNIQUE` or a primary key
  `USING INDEX` an index built concurrently; for `NOT NULL`, validate a
  `CHECK (col IS NOT NULL)` first. No volatile defaults that rewrite a table,
  and no backfills (`UPDATE`, `DELETE`): fill a column in batches from a
  job. A deliberate exception, such as a table with a handful of rows, says
  why with `-- locks: <why>`.

Seeding follows the same rule: the previous server reads what the release
job seeded.

## Rollback

- **By revert.** Revert the promotion pull request, or pin the older commit.
  The deploy sees a server older than the one running and skips the release
  job: the older server serves on the newer schema, which the rules above
  keep it able to do. It refuses to go back past a contract step, which the
  older server may need undone; restore the database to before it
  (point-in-time recovery) instead, or deploy with
  `ALLOW_CONTRACT_ROLLBACK=1` once you know the older server does not use
  what it removed.
- **In an emergency**, before git catches up:
  `gcloud run services update-traffic <service> --to-revisions=<revision>=100`.
  Then revert in git; the next deploy moves all traffic back to the latest
  revision.

## By hand

```sh
# Render only, into OUT_DIR, with placeholder images (no gcloud):
DRY_RUN=1 PLACEHOLDER_IMAGES=1 OUT_DIR=/tmp/release deploy/cloud/release/deploy.sh production

# Render the working tree's templates without git (what CI's test.sh does):
DRY_RUN=1 PLACEHOLDER_IMAGES=1 TEMPLATES=deploy/cloud/release MAIN_HEAD=<commit> \
  deploy/cloud/release/deploy.sh staging

# Deploy staging (gcloud signed in as someone who may deploy there):
deploy/cloud/release/deploy.sh staging
```

`main` resolves to `MAIN_HEAD`, or else the tip of `MAIN_REF` (default
`origin/main`): fetch first, and give `MAIN_HEAD` a commit whose build
finished. Production's workflow sets `STAGED_RECORD` instead, the record of
staging's newest green run: `main` then resolves, per component, to the
commit that record names. `RELEASE_JOB=always` runs the release job
although nothing it depends on changed; `RELEASE_JOB=skip` leaves it out.
`CONTRACT_CHECK=warn` deploys although the running server is not ready for
a contract step. `CHECK_ADDRESS=<ip>` checks the environment at that
address instead of where DNS points its host, for a load balancer its
domain does not point at yet (production before the DNS switch: the
repository variable `CLOUD_PRODUCTION_ADDRESS`). It needs
[mikefarah yq](https://github.com/mikefarah/yq) v4 and node, which GitHub's
runners have.

[`test.sh`](test.sh) runs all of the above against stand-ins for `gcloud`
and `curl`; CI runs it on every pull request.
