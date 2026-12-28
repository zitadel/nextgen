#!/usr/bin/env bash
# Runs the cells try-out's Cloud Run services: the platform from
# services/platform.yaml, then each remote cell from services/cell.yaml,
# with what `tofu output` says about each and IMAGE, an image built from
# deploy/cells/Dockerfile. OpenTofu leaves Cloud Run to this script.
#
#   IMAGE=REGISTRY/nextgen-cells:TAG deploy/cloud/cells-trial/deploy.sh [CELL_ID...]
#   deploy/cloud/cells-trial/deploy.sh --delete
#
# Without CELL_ID it deploys every cell in urlmap.json, the platform first.
# --delete removes every service it made, before `tofu destroy`, and fails
# when one is left. It touches only services with the label trial=cells, which
# its templates set: another service of the same name is never replaced or
# deleted, and the script fails on it.
# DRY_RUN=1 renders into OUT_DIR (default a temporary directory), or with
# --delete names the services it would remove, and calls no gcloud. Needs gcloud signed in to the try-out's project and tofu
# with this directory's state, which says which project that is. PROJECT, when
# set, must name the same one.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
outputs="$(cd "$here" && tofu output -json)"
field() { # jq-like path into the outputs, via node
  node -e 'let v=JSON.parse(process.argv[1]);for(const k of process.argv[2].split("."))v=v?.[k];process.stdout.write(v==null?"":typeof v==="object"?JSON.stringify(v):String(v))' "$outputs" "$1"
}
project="$(field project.value)"
[ -n "$project" ] || { echo "tofu's output names no project: run tofu apply in $here" >&2; exit 1; }
if [ "${PROJECT:-$project}" != "$project" ]; then
  echo "PROJECT is $PROJECT, but the try-out is in $project" >&2
  exit 1
fi
case "$project" in zitadel-cloud-staging | zitadel-cloud-production)
  echo "the cells try-out never runs in $project" >&2
  exit 1
  ;;
esac

# found_service says what Cloud Run has under a service's name in a region:
# "none", "ours" with the try-out's label, or "other". It fails when Cloud Run
# does not answer: only a list that answers without the service says that it
# is not there.
found_service() { # service region
  local found
  found="$(gcloud run services list --project="$project" --region="$2" \
    --filter="metadata.name=$1" --format='value(metadata.name,metadata.labels.trial)')" || {
    echo "could not tell whether the service $1 is in $2" >&2
    return 1
  }
  case "$found" in
    "") echo none ;;
    "$1"$'\t'cells) echo ours ;;
    *) echo other ;;
  esac
}

cells_json="$(field cells.value)"
ids="$(node -e 'const c=JSON.parse(process.argv[1]);const ids=Object.keys(c);ids.sort((a,b)=>(c[a].role==="platform"?0:1)-(c[b].role==="platform"?0:1)||a.localeCompare(b));process.stdout.write(ids.join(" "))' "$cells_json")"

if [ "${1:-}" = --delete ]; then
  left=0
  for id in $ids; do
    service="$(field "cells.value.$id.service")"
    region="$(field "cells.value.$id.region")"
    if [ -n "${DRY_RUN:-}" ]; then
      echo "would delete the service $service in $region of $project"
      continue
    fi
    if ! found="$(found_service "$service" "$region")"; then
      left=1
    elif [ "$found" = none ]; then
      echo "no service $service in $region"
    elif [ "$found" = other ]; then
      echo "the service $service in $region of $project is not the try-out's (no label trial=cells): not deleted" >&2
      left=1
    elif ! gcloud run services delete "$service" --project="$project" --region="$region" --quiet; then
      echo "the service $service in $region was not deleted" >&2
      left=1
    fi
  done
  exit "$left"
fi

: "${IMAGE:?IMAGE names the image to run, built from deploy/cells/Dockerfile}"
[ $# -gt 0 ] && ids="$*"
out="${OUT_DIR:-$(mktemp -d)}"
mkdir -p "$out"

export IMAGE URL NETWORK
URL="$(field url.value)"
NETWORK="$(field network.value)"
platform_url=

# render fills a template's ${NAME}s from the environment, and fails on one
# that is unset or empty rather than render a service without it.
render() {
  node -e '
    const text = require("node:fs").readFileSync(process.argv[1], "utf8");
    process.stdout.write(text.replace(/\$\{([A-Z_]+)\}/g, (_, name) => {
      const value = process.env[name];
      if (!value) { console.error(`${process.argv[1]}: ${name} is not set`); process.exit(1); }
      return value;
    }));' "$1"
}

# Every cell is checked before the first service is replaced.
for id in $ids; do
  [ -n "$(field "cells.value.$id.role")" ] || { echo "cell $id is not in tofu's output: add it to cells.json, regenerate urlmap.json and apply" >&2; exit 1; }
  [ -z "${DRY_RUN:-}" ] || continue
  service="$(field "cells.value.$id.service")"
  region="$(field "cells.value.$id.region")"
  found="$(found_service "$service" "$region")" || exit 1
  if [ "$found" = other ]; then
    echo "a service $service that is not the try-out's (no label trial=cells) is in $region of $project: nothing was deployed" >&2
    exit 1
  fi
done

for id in $ids; do
  role="$(field "cells.value.$id.role")"
  export CELL_ID="$id"
  export SERVICE REGION SERVICE_ACCOUNT SQL_CONNECTION SUBNET JURISDICTION PLATFORM_URL
  SERVICE="$(field "cells.value.$id.service")"
  REGION="$(field "cells.value.$id.region")"
  SERVICE_ACCOUNT="$(field "cells.value.$id.service_account")"
  SQL_CONNECTION="$(field "cells.value.$id.sql_connection")"
  SUBNET="$(field "cells.value.$id.subnet")"
  JURISDICTION="$(node -e 'const m=require(process.argv[1]);process.stdout.write(m.cells.find(c=>c.id===process.argv[2]).jurisdiction)' "$here/../../cells/urlmap.json" "$id")"
  if [ "$role" = cell ] && [ -z "$platform_url" ] && [ -z "${DRY_RUN:-}" ]; then
    platform_id="$(node -e 'process.stdout.write(require(process.argv[1]).cells[0].id)' "$here/../../cells/urlmap.json")"
    platform_url="$(gcloud run services describe "$(field "cells.value.$platform_id.service")" --project="$project" \
      --region="$(field "cells.value.$platform_id.region")" --format='value(status.url)')"
  fi
  PLATFORM_URL="${platform_url:-https://platform.invalid}"
  render "$here/services/$role.yaml" >"$out/$id.yaml"
  if [ -n "${DRY_RUN:-}" ]; then
    echo "rendered $out/$id.yaml"
    continue
  fi
  gcloud run services replace "$out/$id.yaml" --project="$project" --region="$REGION"
done
