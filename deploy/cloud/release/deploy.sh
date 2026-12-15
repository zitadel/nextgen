#!/usr/bin/env bash
# Deploys a release to one environment: the four Cloud Run services and the
# release job that migrates and seeds before the server rolls.
#
#   deploy/cloud/release/deploy.sh <staging|production> <release.yaml>
#
# The release file names one image digest per component (README.md); the
# environment's values (scaling, URL, secrets) are deploy/cloud/<env>/env.sh,
# rendered into the templates beside this script (services/*.yaml,
# release-job.yaml). Needs gcloud signed in as the environment's deployer,
# and mikefarah yq v4.
#
# What it does, in order, stopping at the first failure:
#   1. checks the release: every component, every image a digest, and with
#      RELEASE_REGISTRY set, every image from that registry;
#   2. renders the templates (unset variables fail);
#   3. when the server's image changes, replaces the release job's image and
#      executes it: migrate, then seed. A failure stops the deploy before
#      anything rolls. RELEASE_JOB=skip leaves it out (a rollback: the older
#      server serves on the newer schema, see README.md), RELEASE_JOB=always
#      runs it although the server's image stays;
#   4. replaces the services whose rendered spec changed, server first;
#      Cloud Run keeps the old revision serving when the new one fails;
#   5. checks that each service serves the release's image with all its
#      traffic on its latest revision.
#
# DRY_RUN=1 renders into OUT_DIR (default a temporary directory) and stops.
# CLOUD_PRODUCTION_BRANCH (staging only, by hand): the launcher changes a
# database only from main builds; to try a branch's image, name the branch.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
target="${1:?usage: deploy.sh <env> <release.yaml>}"
release="${2:?usage: deploy.sh <env> <release.yaml>}"
templates="${TEMPLATES:-$here}"
env_file="$here/../$target/env.sh"
[ -f "$env_file" ] || { echo "no values for $target: $env_file" >&2; exit 64; }
# shellcheck source=/dev/null
. "$env_file"

if ! yq --version 2>/dev/null | grep -q 'mikefarah'; then
  echo "deploy.sh needs mikefarah yq v4 (https://github.com/mikefarah/yq)" >&2
  exit 64
fi

# 1. The release.
components=(server cloud-functions docs website)
schema="$(yq '.schema' "$release")"
[ "$schema" = "1" ] || { echo "$release: schema $schema, this script reads 1" >&2; exit 65; }
for c in "${components[@]}"; do
  image="$(yq ".components.\"$c\".image // \"\"" "$release")"
  if ! [[ "$image" =~ ^[a-z0-9.-]+/[^@[:space:]]+@sha256:[0-9a-f]{64}$ ]]; then
    echo "$release: $c needs an image pinned by digest (registry/name@sha256:...), got '${image}'" >&2
    exit 65
  fi
  if [ -n "${RELEASE_REGISTRY:-}" ] && [[ "$image" != "$RELEASE_REGISTRY/"* ]]; then
    echo "$release: $c's image is not from $RELEASE_REGISTRY, where only main's builds go" >&2
    exit 65
  fi
done
export SERVER_IMAGE FUNCTIONS_IMAGE DOCS_IMAGE WEBSITE_IMAGE
SERVER_IMAGE="$(yq '.components.server.image' "$release")"
FUNCTIONS_IMAGE="$(yq '.components."cloud-functions".image' "$release")"
DOCS_IMAGE="$(yq '.components.docs.image' "$release")"
WEBSITE_IMAGE="$(yq '.components.website.image' "$release")"
commit="$(yq '.source.commit // ""' "$release")"

# Every span, metric and log names the environment and the commit.
export ENV_NAME PROJECT URL SQL_INSTANCE RUN_SA \
  SERVER_MIN_INSTANCES SERVER_MAX_INSTANCES WEB_MAX_INSTANCES \
  DB_URL_SECRET DB_URL_VERSION MIGRATOR_URL_SECRET MIGRATOR_URL_VERSION \
  MASTER_KEY_SECRET MASTER_KEY_VERSION MASTER_KEY_ID_SECRET MASTER_KEY_ID_VERSION \
  ADMIN_USER_SECRET ADMIN_USER_VERSION COMMIT_LABEL OTEL_ATTRIBUTES
COMMIT_LABEL="${commit:0:12}"
COMMIT_LABEL="${COMMIT_LABEL:-unknown}"
OTEL_ATTRIBUTES="deployment.environment.name=${ENV_NAME},gcp.project_id=${PROJECT}"
if [ -n "$commit" ]; then
  OTEL_ATTRIBUTES+=",vcs.ref.head.name=main,vcs.ref.head.revision=${commit},vcs.repository.url.full=https://github.com/zitadel/nextgen"
fi

# 2. Render. envsubst with nu: a variable env.sh does not set fails.
out="${OUT_DIR:-$(mktemp -d)}"
mkdir -p "$out"
render() { # template, output
  yq '(.. | select(tag == "!!str")) |= envsubst(nu)' "$1" >"$2"
}
render "$templates/release-job.yaml" "$out/release-job.yaml"
for c in "${components[@]}"; do
  render "$templates/services/$c.yaml" "$out/$c.yaml"
done
if [ -n "${CLOUD_PRODUCTION_BRANCH:-}" ]; then
  [ "$ENV_NAME" = "staging" ] || { echo "CLOUD_PRODUCTION_BRANCH is for staging only" >&2; exit 64; }
  for f in release-job server; do
    yq -i '(.. | select(has("containers")) | .containers[0].env) += [{"name": "CLOUD_PRODUCTION_BRANCH", "value": strenv(CLOUD_PRODUCTION_BRANCH)}]' "$out/$f.yaml"
  done
fi
if [ "${DRY_RUN:-}" = "1" ]; then
  echo "rendered into $out"
  exit 0
fi

gc=(--project="$PROJECT" --region="$REGION" --quiet)
running_image() { # service
  gcloud run services describe "$1" "${gc[@]}" --format='value(spec.template.spec.containers[0].image)' 2>/dev/null || true
}
# The rendered spec without the commit label: a release that leaves a
# service's spec as it is leaves the service alone.
spec_hash() { # rendered file
  yq 'del(.. | select(has("commit")) | .commit)' "$1" | sha256sum | cut -c1-16
}
running_hash() { # service
  gcloud run services describe "$1" "${gc[@]}" \
    --format='value(metadata.annotations."release.zitadel.com/spec")' 2>/dev/null || true
}

# 3. Migrate and seed with the server image the release rolls.
case "${RELEASE_JOB:-auto}" in
  auto) [ "$(running_image server)" != "$SERVER_IMAGE" ] && run_job=1 || run_job=0 ;;
  always) run_job=1 ;;
  skip) run_job=0 ;;
  *) echo "RELEASE_JOB is auto, always or skip" >&2; exit 64 ;;
esac
if [ "$run_job" = 0 ]; then
  echo "release job: not run (RELEASE_JOB=${RELEASE_JOB:-auto}; the server's image does not change, or a rollback)"
else
  echo "release job: migrating and seeding with $SERVER_IMAGE"
  gcloud run jobs replace "$out/release-job.yaml" "${gc[@]}"
  gcloud run jobs execute release "${gc[@]}" --wait
fi

# 4. Roll, server first: it serves what the release job migrated.
for c in "${components[@]}"; do
  hash="$(spec_hash "$out/$c.yaml")"
  if [ "$(running_hash "$c")" = "$hash" ]; then
    echo "$c: unchanged"
    continue
  fi
  echo "$c: rolling"
  yq -i ".metadata.annotations.\"release.zitadel.com/spec\" = \"$hash\"" "$out/$c.yaml"
  gcloud run services replace "$out/$c.yaml" "${gc[@]}"
done

# 5. What serves is what the release names.
failed=0
for c in "${components[@]}"; do
  want="$(yq '.spec.template.spec.containers[0].image' "$out/$c.yaml")"
  state="$(gcloud run services describe "$c" "${gc[@]}" --format=json)"
  got="$(jq -r '.spec.template.spec.containers[0].image' <<<"$state")"
  ready="$(jq -r '[.status.conditions[] | select(.type == "Ready")][0].status' <<<"$state")"
  latest="$(jq -r '.status.latestReadyRevisionName == .status.latestCreatedRevisionName' <<<"$state")"
  traffic="$(jq -r '[.status.traffic[] | select(.latestRevision == true) | .percent] | add // 0' <<<"$state")"
  if [ "$got" != "$want" ] || [ "$ready" != "True" ] || [ "$latest" != "true" ] || [ "$traffic" != "100" ]; then
    echo "$c: image $got (want $want), ready $ready, latest revision ready $latest, traffic on latest ${traffic}%" >&2
    failed=1
  else
    echo "$c: serves $(jq -r '.status.latestReadyRevisionName' <<<"$state")"
  fi
done
exit "$failed"
