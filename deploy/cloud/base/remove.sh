#!/usr/bin/env bash
# Deletes what `tofu apply` cannot: what the deploy workflows made (Cloud Run
# services and jobs), the databases (protected against deletion) and the
# staging assets bucket (not empty). Every step skips what is already gone,
# so it can run again. infra.yml runs it, right before the apply.
set -euo pipefail

region=europe-west3

for project in zitadel-cloud-preview zitadel-cloud-staging; do
  for kind in services jobs; do
    names="$(gcloud run "$kind" list --project="$project" --region="$region" --format='value(metadata.name)')"
    for name in $names; do
      gcloud run "$kind" delete "$name" --project="$project" --region="$region" --quiet
    done
  done
done

for environment in preview staging; do
  project="zitadel-cloud-$environment"
  found="$(gcloud sql instances list --project="$project" --filter="name=$environment" --format='value(name)')"
  if [ -n "$found" ]; then
    gcloud sql instances patch "$environment" --project="$project" --no-deletion-protection --quiet
    gcloud sql instances delete "$environment" --project="$project" --quiet
  fi
done

bucket=zitadel-cloud-staging-assets
found="$(gcloud storage buckets list --project=zitadel-cloud-staging --filter="name=$bucket" --format='value(name)')"
if [ -n "$found" ]; then
  gcloud storage rm --recursive "gs://$bucket" --quiet
fi
