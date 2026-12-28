#!/usr/bin/env bash
# Runs the cells try-out's Cloud Run services: the platform from
# services/platform.yaml, then each remote cell from services/cell.yaml,
# with what `tofu output` says about each and IMAGE, an image built from
# deploy/cells/Dockerfile. Leaves Cloud Run to this script, as deploy/cloud
# leaves it to its deploy workflows.
#
#   IMAGE=REGISTRY/nextgen-cells:TAG deploy/cloud/cells-trial/deploy.sh [CELL_ID...]
#   deploy/cloud/cells-trial/deploy.sh --delete
#
# Without CELL_ID it deploys every cell in urlmap.json, the platform first.
# --delete removes every service it made, before `tofu destroy`, and fails
# when one is left.
# DRY_RUN=1 renders into OUT_DIR (default a temporary directory), or with
# --delete names the services it would remove, and calls no gcloud. Needs gcloud signed in to the try-out's project and tofu with
# this directory's state.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
project="${PROJECT:-zitadel-cloud-preview}"
case "$project" in zitadel-cloud-staging | zitadel-cloud-production)
  echo "the cells try-out never runs in $project" >&2
  exit 1
  ;;
esac

outputs="$(cd "$here" && tofu output -json)"
field() { # jq-like path into the outputs, via node
  node -e 'let v=JSON.parse(process.argv[1]);for(const k of process.argv[2].split("."))v=v?.[k];process.stdout.write(v==null?"":typeof v==="object"?JSON.stringify(v):String(v))' "$outputs" "$1"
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
    # Only a list that answers without the service says that it is gone.
    if ! found="$(gcloud run services list --project="$project" --region="$region" \
      --filter="metadata.name=$service" --format='value(metadata.name)')"; then
      echo "could not tell whether the service $service is in $region" >&2
      left=1
    elif [ -z "$found" ]; then
      echo "no service $service in $region"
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

for id in $ids; do
  role="$(field "cells.value.$id.role")"
  [ -n "$role" ] || { echo "cell $id is not in tofu's output: add it to cells.json, regenerate urlmap.json and apply" >&2; exit 1; }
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
