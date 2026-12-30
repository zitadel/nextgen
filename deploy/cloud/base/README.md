# deploy/cloud/base

What the hosted cloud's environments on Google Cloud share, and its pull
request previews, as one flat OpenTofu root. Staging and production are
[`../environment`](../environment/README.md). Neither root owns a Cloud Run
service or an image version: deploy workflows do.

| Project | Holds |
| --- | --- |
| `zitadel-cloud-infra` | state bucket, private image registries `cloud` (pull requests) and `release` (main only), GitHub federation, the GitHub identities |
| `zitadel-cloud-preview` | the preview Cloud SQL instance, the identity previews run as, preview secrets |

## Turning it on

The hosted cloud runs on Vercel. No workflow signs in to Google until the
repository variable `GOOGLE_CLOUD` is `on`. The first trial's resources were
deleted on 23 December 2026; the projects, the state bucket, `tf-plan` and
`tf-apply` stayed. To run it again, after this is on `main`:

1. Set `GOOGLE_CLOUD` to `on`. Every push and pull request now deploys, and
   fails until the steps below are done. No merge waits for these runs.
2. Run `infra.yml` on `main` for `base` with `apply`. The previews' database
   costs money from here, used or not.
3. Run `set-secrets.sh preview`, and push to a pull request for its preview.
4. Bring up [staging](../environment/README.md#staging).

[Production](../environment/README.md#production) comes later, or not at all:
nothing above touches its project.

## How changes land

1. A pull request runs `tofu fmt -check`, `tofu validate` and `tofu test` with
   no credentials.
2. After the merge, with `GOOGLE_CLOUD` on, `infra.yml` plans `base`, `staging`
   and, with `CLOUD_PRODUCTION` on, `production` on `main` as `tf-plan`
   (read-only) and writes the plans to the job summary, deletes and replaces
   first.
3. To apply one of them, run `infra.yml` by hand on `main`, name it and tick
   `apply`. The apply job runs as `tf-apply` in the `infra` environment and
   applies the plan the same run made.

GitHub signs in through Workload Identity Federation: Google checks the
repository's numeric id, and `tf-plan` / `tf-apply` accept `infra.yml` on
`main` only. No key is stored.

## What never goes here

Secret values, state, firewall rules that name a customer or an address, and
access grants for one person. That holds for `../environment` too. Scripts set
the secret values, so the state never holds them:
`set-secrets.sh preview|staging|production` sets the migrator login, the master
key and the root admin, all at once after the first apply and one part at a
time later (`--only db|app|admin`).

Previews themselves are deployed by
[`cloud-preview.yml`](../../../.github/workflows/cloud-preview.yml) from the
image in [`../image`](../image/).

## Running it by hand

```sh
cd deploy/cloud/base
tofu init
tofu plan
```

The lock files pin `hashicorp/google` to the OpenTofu registry's builds for
Linux and macOS (amd64 and arm64).
