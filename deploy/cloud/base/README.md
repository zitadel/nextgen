# deploy/cloud/base

What is left of the Google Cloud trial, only to remove it. The hosted cloud
runs on Vercel ([ADR 100](../../../docs/adrs/100-hosted-cloud-platform.md)).

The files declare only what the removal itself runs with: the state bucket,
the GitHub sign-in and the `tf-plan` and `tf-apply` identities. Everything
else the state still knows is therefore planned for deletion.

1. After the merge, `infra.yml` plans on `main` and lists the deletions in the
   job summary.
2. Running `infra.yml` on `main` with `remove` ticked deletes them. It first
   deletes what OpenTofu never owned or refuses to delete: the Cloud Run
   services and jobs, the two databases (protected against deletion) and the
   staging assets bucket (not empty). The databases' data is gone for good.
   A run that failed halfway can be run again.
3. A last pull request then deletes this directory and `infra.yml`.

The four `zitadel-cloud-*` projects stay, with nothing in them that runs.
