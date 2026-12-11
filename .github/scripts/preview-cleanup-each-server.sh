#!/usr/bin/env bash
# Runs the launcher built by preview-cleanup.yml once per preview Postgres
# server whose URL the job has: `preview`, then the cells' `preview-eu1` and
# `preview-us1` where those exist. A failure on one server does not stop the
# others; the script fails at the end if any did.
set -uo pipefail

status=0
ran=0
for var in PREVIEW_URL PREVIEW_EU1_URL PREVIEW_US1_URL; do
  url="${!var:-}"
  if [ -z "$url" ]; then
    echo "skipping $var: not set"
    continue
  fi
  ran=$((ran + 1))
  echo "::group::$var"
  CLOUD_MIGRATOR_DATABASE_URL="$url" "$RUNNER_TEMP/launcher" "$@" || status=1
  echo "::endgroup::"
done
if [ "$ran" -eq 0 ]; then
  echo "no preview server URL is set (secret CLOUD_PREVIEW_MIGRATOR_DATABASE_URL)" >&2
  exit 1
fi
exit "$status"
