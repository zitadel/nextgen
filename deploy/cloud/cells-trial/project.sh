# shellcheck shell=bash
# Sourced by deploy.sh and set-secrets.sh before their first cloud call: which
# project the try-out is in, as OpenTofu's state in this directory says it.
#
#   outputs  what `tofu output -json` answers
#   field    reads a dotted path from it
#   project  the try-out's project
#
# Ends the script when the state names no project, when PROJECT is set to
# another one, and in staging and production.
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Not the script's stdin, which may hold a join token.
outputs="$(cd "$here" && tofu output -json </dev/null)"
field() { # jq-like path into the outputs, via node
  node -e 'let v=JSON.parse(process.argv[1]);for(const k of process.argv[2].split("."))v=v?.[k];process.stdout.write(v==null?"":typeof v==="object"?JSON.stringify(v):String(v))' "$outputs" "$1" </dev/null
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
