# deploy/cloud/base

The basics of the hosted cloud on Google Cloud, as one flat OpenTofu root.
It never owns a Cloud Run service or an image version: deploy workflows do.

| Project | Holds |
| --- | --- |
| `zitadel-cloud-infra` | state bucket, private image registries `cloud` (pull requests) and `release` (main only), GitHub federation, the GitHub identities |
| `zitadel-cloud-preview` | the preview Cloud SQL instance, the identity previews run as, preview secrets |
| `zitadel-cloud-staging` | staging: its Cloud SQL instance, load balancer with Cloud CDN and Cloud Armor, the identity its services run as, its secrets |
| `zitadel-cloud-production` | production on `preview.zitadel.com`, in staging's shape: its Cloud SQL instance, load balancer, certificate, the identity its services run as, its secrets |

## Turning it on

The hosted cloud runs on Vercel. No workflow signs in to Google until the
repository variable `GOOGLE_CLOUD` is `on`. The first trial's resources were
deleted on 23 December 2026; the projects, the state bucket, `tf-plan` and
`tf-apply` stayed. To run it again, after this is on `main`:

1. Give `tf-apply` its role on `zitadel-cloud-production` (step 1 under
   [Production](#production)). The root holds every environment, so one apply
   creates production's database and load balancer too. To leave production
   out, remove `production*.tf` and what refers to it first.
2. Set `GOOGLE_CLOUD` to `on`. Every push and pull request now deploys, and
   fails until steps 3 and 4 are done. No merge waits for these runs.
3. Run `infra.yml` on `main` with `apply`. The databases cost money from here,
   used or not.
4. Run `set-secrets.sh preview` and `set-secrets.sh staging`.
5. Point the A record of `staging.zitadel.io` at staging's new address, without
   a proxy in front, so Google can issue its certificate.
6. Run `cloud-staging.yml`, and push to a pull request for its preview.

## How changes land

1. A pull request runs `tofu fmt -check` and `tofu validate` with no credentials.
2. After the merge, with `GOOGLE_CLOUD` on, `infra.yml` plans on `main` as `tf-plan` (read-only) and
   writes the plan to the job summary, deletes and replaces first.
3. To apply, run `infra.yml` by hand on `main` with `apply` ticked. The apply
   job runs as `tf-apply` in the `infra` environment and applies the plan the
   same run made.

GitHub signs in through Workload Identity Federation: Google checks the
repository's numeric id, and `tf-plan` / `tf-apply` accept `infra.yml` on
`main` only. No key is stored.

## What never goes here

Secret values, state, firewall rules that name a customer or an address, and
access grants for one person. Scripts set the secret values, so the state
never holds them: `set-secrets.sh preview|staging` sets the migrator login,
the master key and the root admin, all at once after the first apply and
one part at a time later (`--only db|app|admin`). `set-secrets.sh production`
does the same for production.

Previews themselves are deployed by
[`cloud-preview.yml`](../../../.github/workflows/cloud-preview.yml) from the
image in [`../image`](../image/).

## Staging

Staging has production's shape at its smallest size: one Cloud Run service
per component (`server`, `cloud-functions`, `docs`, `website`) behind one
global load balancer on `staging.zitadel.io`. The load balancer's URL map
routes as `vercel.json` does; Cloud CDN caches what the services mark
cacheable; Cloud Armor throttles each address. The services take traffic
from the load balancer only. No collector runs: the server and the Next.js
apps send their traces and metrics to Google themselves, and logs go to
Cloud Logging through stdout.

- `routes.json` is the URL map's routes (`lb.tf`, staging's and
  production's), generated from `vercel.json`
  by the router's `urlmap` command. A test fails when the two drift; in
  `apps/api`, `go test ./cmd/cloud-router -update` writes it again.
- [`cloud-staging.yml`](../../../.github/workflows/cloud-staging.yml) builds
  the images on every push to `main` into the `release` registry
  (`release.tf`) and deploys them as a release:
  [`deploy/cloud/release/`](../release/README.md) holds the services' shape,
  the release job that migrates first, and the deploy script, which a
  rollback by hand runs too.
- `staging-assets.tf` keeps every build's hashed assets (`_next/static`,
  `docs/_next/static`, `console/assets`) in a bucket that the load balancer
  serves those prefixes from, so an open tab of an older deploy still finds
  its chunks. `cloud-staging.yml` uploads before it rolls the services.

## Production

Production is staging's shape on `preview.zitadel.com`
(`production*.tf`), with a database that keeps 14 days of point-in-time
recovery. Its certificate comes from Certificate Manager with DNS
authorization, so Google issues it before the domain points here, and the
first deploy is checked at the balancer's address. Bringing it up, in order:

1. Once, by hand, as a project owner: let `tf-apply` manage the project,
   which it cannot grant itself.

   ```sh
   gcloud projects add-iam-policy-binding zitadel-cloud-production \
     --member=serviceAccount:tf-apply@zitadel-cloud-infra.iam.gserviceaccount.com \
     --role=roles/owner --condition=None
   ```

2. Run `infra.yml` on `main` with `apply`. Its output
   `production_dns_records` names the two records for the domain's zone.
3. Check that `zitadel.com` has no CAA record, or one that allows
   `pki.goog` (Google Trust Services issues the certificate). Add the
   certificate's CNAME (`_acme-challenge.preview.zitadel.com`) only, keep it
   for good (renewals use it), and wait until `gcloud certificate-manager
   certificates describe production --project=zitadel-cloud-production`
   says `ACTIVE`.
4. `deploy/cloud/base/set-secrets.sh production`, once: every secret at
   version 1, which `deploy/cloud/production/env.sh` pins. A second full
   run writes version 2 and a new database password, which the pinned
   version 1 no longer matches: after any run, compare
   `gcloud secrets versions list <secret> --project=zitadel-cloud-production`
   with `env.sh`.
5. Set the repository variables `CLOUD_PRODUCTION_ADDRESS` (the balancer's
   address) and `CLOUD_PRODUCTION` = `on`, and copy what staging's bucket
   already holds, so an older commit promoted later finds its chunks too:

   ```sh
   gcloud storage cp --recursive --no-clobber \
     "gs://zitadel-cloud-staging-assets/*" gs://zitadel-cloud-production-assets/
   ```

6. Let one push to `main` deploy staging (it now also uploads to
   production's asset bucket), then run `cloud-promote.yml` and merge its
   pull request: `cloud-production.yml` deploys and checks
   `https://preview.zitadel.com` at the balancer's address.
7. Lower the TTL of `preview.zitadel.com` ahead of time, then replace its
   CNAME to Vercel with an A record to the address, and delete
   `CLOUD_PRODUCTION_ADDRESS`.

## Running it by hand

```sh
cd deploy/cloud/base
tofu init
tofu plan
```

The lock file pins `hashicorp/google` to the OpenTofu registry's builds for Linux
and macOS (amd64 and arm64).
