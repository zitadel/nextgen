# deploy/cloud/base

The basics of the hosted cloud on Google Cloud, as one flat OpenTofu root.
It never owns a Cloud Run service or an image version: deploy workflows do.

| Project | Holds |
| --- | --- |
| `zitadel-cloud-infra` | state bucket, private image registry `cloud`, GitHub federation, the GitHub identities |
| `zitadel-cloud-preview` | the preview Cloud SQL instance, the identity previews run as, preview secrets |
| `zitadel-cloud-production` | nothing yet: it starts once previews run, with the control plane only |

## How changes land

1. A pull request runs `tofu fmt -check` and `tofu validate` with no credentials.
2. After the merge, `infra.yml` plans on `main` as `tf-plan` (read-only) and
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
never holds them: `set-preview-db-password.sh` the migrator login,
`set-preview-app-secrets.sh` the previews' master key and root admin.

Previews themselves are deployed by
[`cloud-preview.yml`](../../../.github/workflows/cloud-preview.yml) from the
image in [`../image`](../image/).

## Running it by hand

```sh
cd deploy/cloud/base
tofu init
tofu plan
```

The lock file pins `hashicorp/google` to the OpenTofu registry's builds for Linux
and macOS (amd64 and arm64).
