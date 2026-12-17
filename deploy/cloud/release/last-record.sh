#!/usr/bin/env bash
# Finds a green run of a deploy workflow on main that kept its record (the
# `release` artifact: deploy.sh's RECORD, what each component deployed) and
# downloads that record.
#
#   deploy/cloud/release/last-record.sh <workflow file> <dir> [run id]
#
# Without a run id, the newest such run. Prints run=<id> (a line for
# $GITHUB_OUTPUT); the record lands in <dir>/release.yaml.
# Exits 3 when no run kept a record. Needs gh, jq, GITHUB_REPOSITORY and a
# GH_TOKEN that reads the repository's Actions.
set -euo pipefail

workflow="${1:?usage: last-record.sh <workflow file> <dir> [run id]}"
dir="${2:?usage: last-record.sh <workflow file> <dir> [run id]}"
run="${3:-}"
repo="${GITHUB_REPOSITORY:?}"

kept() { # run id -> how many unexpired `release` artifacts it has
  gh api "repos/${repo}/actions/runs/$1/artifacts" \
    --jq '[.artifacts[] | select(.name == "release" and (.expired | not))] | length'
}

if [ -z "$run" ]; then
  for id in $(gh api "repos/${repo}/actions/workflows/${workflow}/runs?branch=main&status=success&per_page=30" \
    --jq '.workflow_runs[] | select(.event != "pull_request") | .id'); do
    if [ "$(kept "$id")" != 0 ]; then
      run="$id"
      break
    fi
  done
  [ -n "$run" ] || { echo "no green ${workflow} run on main kept a record" >&2; exit 3; }
fi
[[ "$run" =~ ^[0-9]+$ ]] || { echo "run id '${run}' is not a number" >&2; exit 64; }

info="$(gh api "repos/${repo}/actions/runs/${run}")"
if [ "$(jq -r .path <<<"$info")" != ".github/workflows/${workflow}" ] ||
  [ "$(jq -r .head_branch <<<"$info")" != main ] ||
  [ "$(jq -r .event <<<"$info")" = pull_request ] ||
  [ "$(jq -r .conclusion <<<"$info")" != success ]; then
  echo "run ${run} is not a green ${workflow} run on main" >&2
  exit 65
fi
# A tag named main reports head_branch main as well: the run's commit has to
# be on the branch.
sha="$(jq -r .head_sha <<<"$info")"
case "$(gh api "repos/${repo}/compare/${sha}...refs/heads/main" --jq .status)" in
  ahead | identical) ;;
  *)
    echo "run ${run}'s commit ${sha} is not on main" >&2
    exit 65
    ;;
esac
[ "$(kept "$run")" != 0 ] || {
  echo "run ${run} kept no record: it deployed nothing (a newer push superseded it), or the record expired" >&2
  exit 65
}

mkdir -p "$dir"
gh run download "$run" --repo "$repo" --name release --dir "$dir" >&2
[ -f "$dir/release.yaml" ] || { echo "run ${run}'s record has no release.yaml" >&2; exit 65; }
echo "run=${run}"
