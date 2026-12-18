#!/usr/bin/env bash
# Runs one cloud launcher command as a one-off Cloud Run job in
# zitadel-cloud-preview, on the given image, with the preview instance and
# the migrator's URL, waits for it and deletes the job. For
# cloud-preview-maintenance.yml: a GitHub runner cannot reach the database.
#
#   cloud-preview-job.sh <job-name> <image> <launcher args...>
#
# With OPEN_BRANCHES_FILE set, the job finds that file's lines at
# /tmp/open-branches before the launcher starts.
set -euo pipefail

name="$1" image="$2"
shift 2
: "${PROJECT:?}" "${REGION:?}" "${SQL_INSTANCE:?}" "${RUN_SA:?}"

# The image's entrypoint migrates and serves; the job runs a shell instead,
# which writes the branch list and hands over to the launcher.
envfile="$(mktemp)"
trap 'rm -f "$envfile"' EXIT
jq -n --rawfile branches "${OPEN_BRANCHES_FILE:-/dev/null}" '{OPEN_BRANCHES: $branches}' >"$envfile"
script='printf "%s" "$OPEN_BRANCHES" >/tmp/open-branches && exec nextgen-launcher "$@"'

# gcloud splits --args on the delimiter between the carets. Git refuses ~
# in a branch name, and the script holds none.
args="^~^"
for arg in -c "$script" sh "$@"; do args+="${arg}~"; done
args="${args%\~}"

status=0
gcloud run jobs deploy "$name" \
  --project="$PROJECT" --region="$REGION" \
  --image="$image" \
  --service-account="$RUN_SA" \
  --set-cloudsql-instances="$SQL_INSTANCE" \
  --set-secrets="CLOUD_MIGRATOR_DATABASE_URL=preview-db-migrator-url:latest" \
  --env-vars-file="$envfile" \
  --command=sh \
  --args="$args" \
  --max-retries=0 --task-timeout=300 \
  --execute-now --wait --quiet || status=$?
gcloud run jobs delete "$name" --project="$PROJECT" --region="$REGION" --quiet || true
exit "$status"
