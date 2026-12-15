#!/usr/bin/env bash
# Deploys an environment's release file: the four Cloud Run services and the
# release job that migrates and seeds before the server rolls.
#
#   deploy/cloud/release/deploy.sh <staging|production> [release.yaml]
#
# The file (default deploy/cloud/<env>/release.yaml, README.md) says what
# each component follows: a branch, a commit or a version. This script turns
# that into the commit and the image digest it deploys, and writes them to
# RECORD (default OUT_DIR/release.resolved.yaml), the record of the deploy.
# The environment's values (scaling, URL, secrets) are deploy/cloud/<env>/env.sh;
# the services' shape is the templates of each component's own commit, the
# shape its images were built and staged with. Needs git with main's history
# (MAIN_REF, default origin/main), gcloud signed in as the environment's
# deployer, mikefarah yq v4, jq, curl and node.
#
# In order, stopping at the first failure:
#   1. reads the file and resolves each component: a branch to the commit
#      STAGED_RECORD names for it (production: what staging deployed), else
#      to MAIN_HEAD, else to MAIN_REF's tip; a version to its tag
#      v<version>; every commit must be on main, and its image is the one
#      main's build tagged main-<commit> in the release registry;
#   2. renders the templates (a variable env.sh does not set fails);
#   3. tells a rollback (the server's commit is older than the one running)
#      from a release, and refuses a rollback past a contract step;
#   4. runs the release job (migrate, then seed) with the new server image
#      when the image or the job's spec changes, unless it is a rollback.
#      First it refuses migrations that take away what the running server
#      still uses (a contract step it is not ready for; CONTRACT_CHECK=warn,
#      staging's, only warns). After the job it checks the environment: the
#      running release, on the new schema;
#   5. with KEEP_TAG_PREFIX (production), tags every pinned image so the
#      registry keeps it;
#   6. replaces the server, then cloud-functions, docs and website side by
#      side; a service whose spec is unchanged and healthy stays as it is;
#   7. checks that each service serves its image with all traffic on its
#      newest revision, and checks the environment again.
#
# RELEASE_JOB=always|skip overrides step 4's choice. ALLOW_CONTRACT_ROLLBACK=1
# rolls back past a contract step anyway (README.md, "Rollback").
# CHECK_ADDRESS=<ip> checks the environment at that address instead of where
# DNS points URL's host: a load balancer its domain does not point at yet.
#
# DRY_RUN=1 stops after step 2, without Cloud Run. With it:
#   PLACEHOLDER_IMAGES=1  asks no registry: placeholder digests;
#   TEMPLATES=<dir>       renders these templates and checks no commit in
#                         git (a test of the working tree's templates).
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
target="${1:?usage: deploy.sh <env> [release.yaml]}"
release="${2:-$here/../$target/release.yaml}"
env_file="$here/../$target/env.sh"
[ -f "$env_file" ] || { echo "no values for $target: $env_file" >&2; exit 64; }
# shellcheck source=/dev/null
. "$env_file"

die() { echo "$*" >&2; exit 65; }
dry="${DRY_RUN:-}"
if [ -n "${PLACEHOLDER_IMAGES:-}${TEMPLATES:-}" ] && [ "$dry" != 1 ]; then
  echo "PLACEHOLDER_IMAGES and TEMPLATES are for DRY_RUN=1 only" >&2
  exit 64
fi
if ! yq --version 2>/dev/null | grep -q 'mikefarah'; then
  echo "deploy.sh needs mikefarah yq v4 (https://github.com/mikefarah/yq)" >&2
  exit 64
fi

components=(server cloud-functions docs website)
migrations=apps/api/internal/storage/dialect/postgres/migration/sql
main_ref="${MAIN_REF:-origin/main}"
out="${OUT_DIR:-$(mktemp -d)}"
mkdir -p "$out"

# 1. What each component follows, and the commit that is.
[ "$(yq '.schema' "$release")" = 2 ] || die "$release: schema $(yq '.schema' "$release"), this script reads 2"
extra="$(yq '.components | keys | .[] | select(. != "server" and . != "cloud-functions" and . != "docs" and . != "website")' "$release")"
[ -z "$extra" ] || die "$release: unknown component(s): $extra"
for c in "${components[@]}"; do
  [ "$(yq ".components.\"$c\" | tag" "$release")" = '!!map' ] ||
    die "$release: $c is missing; name a branch, commit or version for each of ${components[*]}"
done

declare -A follows commit image
resolve() { # component
  local c="$1" kind value sha
  kind="$(yq ".components.\"$c\" | keys | .[]" "$release" | tr '\n' ' ')"
  case "$kind" in
    "branch ") value="$(yq ".components.\"$c\".branch" "$release")"
      # Only main's builds go to the release registry.
      [ "$value" = main ] || die "$release: $c follows branch '$value'; only main's builds are released"
      if [ -n "${STAGED_RECORD:-}" ]; then
        # Per component, so a build staging holds back stays back here too.
        [ -f "$STAGED_RECORD" ] || die "$release: $c follows main, but there is no record of what staging runs ($STAGED_RECORD)"
        sha="$(yq ".components.\"$c\".commit // \"\"" "$STAGED_RECORD")"
        [ -n "$sha" ] || die "$release: $c follows main, but $STAGED_RECORD names no commit for it"
      else
        sha="${MAIN_HEAD:-}"
      fi
      if [ -z "$sha" ]; then
        [ -n "${TEMPLATES:-}" ] && die "$release: $c follows main; set MAIN_HEAD"
        sha="$(git rev-parse --verify "${main_ref}^{commit}")"
      fi ;;
    "commit ") value="$(yq ".components.\"$c\".commit" "$release")"; sha="$value" ;;
    "version ") value="$(yq ".components.\"$c\".version" "$release")"
      [ -z "${TEMPLATES:-}" ] || die "$release: $c names a version, which TEMPLATES cannot resolve"
      sha="$(git rev-parse --verify --quiet "refs/tags/v${value#v}^{commit}")" ||
        die "$release: $c's version $value has no tag v${value#v}" ;;
    *) die "$release: $c needs exactly one of branch, commit or version" ;;
  esac
  [[ "$sha" =~ ^[0-9a-f]{40}$ ]] || die "$release: $c resolves to '$sha', not a full commit id"
  if [ -z "${TEMPLATES:-}" ]; then
    # Images, templates and migrations come from main only.
    git merge-base --is-ancestor "$sha" "$main_ref" 2>/dev/null ||
      die "$release: $c's commit $sha is not on $main_ref"
  fi
  follows[$c]="${kind% } ${value}"
  commit[$c]="$sha"
}
for c in "${components[@]}"; do resolve "$c"; done

# The image main's build of that commit tagged: one build per commit.
for c in "${components[@]}"; do
  if [ -n "${PLACEHOLDER_IMAGES:-}" ]; then
    image[$c]="$RELEASE_REGISTRY/$c@sha256:$(printf '%s' "$c${commit[$c]}" | sha256sum | cut -c1-64)"
    continue
  fi
  digest="$(gcloud artifacts docker images describe "$RELEASE_REGISTRY/$c:main-${commit[$c]}" \
    --format='value(image_summary.digest)')" && [ -n "$digest" ] ||
    die "$c: could not read main-${commit[$c]} from the release registry (gcloud's error is above); if the image is missing, has main's build of that commit finished?"
  image[$c]="$RELEASE_REGISTRY/$c@$digest"
done

{
  echo "# What deploy.sh deployed: each component's commit and image."
  echo "schema: 2"
  echo "environment: $ENV_NAME"
  [ -z "${GITHUB_RUN_ID:-}" ] || echo "run: ${GITHUB_RUN_ID}"
  echo "components:"
  for c in "${components[@]}"; do
    echo "  $c:"
    echo "    follows: ${follows[$c]}"
    echo "    commit: ${commit[$c]}"
    echo "    image: ${image[$c]}"
  done
} >"${RECORD:=$out/release.resolved.yaml}"
yq -e '.' "$RECORD" >/dev/null

# 2. Render each component with its own commit's templates; the release job
# with the server's.
templates() { # commit -> a directory holding that commit's deploy/cloud/release
  if [ -n "${TEMPLATES:-}" ]; then echo "$TEMPLATES"; return; fi
  local dir="$out/templates/$1"
  if [ ! -d "$dir" ]; then
    mkdir -p "$dir"
    git archive "$1" deploy/cloud/release | tar -x -C "$dir" ||
      die "commit $1 has no deploy/cloud/release: it predates releases"
  fi
  echo "$dir/deploy/cloud/release"
}
export ENV_NAME PROJECT URL SQL_INSTANCE RUN_SA \
  SERVER_MIN_INSTANCES SERVER_MAX_INSTANCES WEB_MAX_INSTANCES \
  DB_URL_SECRET DB_URL_VERSION MIGRATOR_URL_SECRET MIGRATOR_URL_VERSION \
  MASTER_KEY_SECRET MASTER_KEY_VERSION MASTER_KEY_ID_SECRET MASTER_KEY_ID_VERSION \
  ADMIN_USER_SECRET ADMIN_USER_VERSION \
  SERVER_IMAGE FUNCTIONS_IMAGE DOCS_IMAGE WEBSITE_IMAGE \
  COMMIT OTEL_ATTRIBUTES
SERVER_IMAGE="${image[server]}" FUNCTIONS_IMAGE="${image[cloud-functions]}"
DOCS_IMAGE="${image[docs]}" WEBSITE_IMAGE="${image[website]}"
render() { # component whose commit labels it, template, output
  # The commit labels the service and its revisions, and every span, metric
  # and log names it.
  COMMIT="${commit[$1]}"
  OTEL_ATTRIBUTES="deployment.environment.name=${ENV_NAME},gcp.project_id=${PROJECT},vcs.ref.head.name=main,vcs.ref.head.revision=${COMMIT},vcs.repository.url.full=https://github.com/zitadel/nextgen"
  yq '(.. | select(tag == "!!str")) |= envsubst(nu)' "$2" >"$3"
}
render server "$(templates "${commit[server]}")/release-job.yaml" "$out/release-job.yaml"
for c in "${components[@]}"; do
  render "$c" "$(templates "${commit[$c]}")/services/$c.yaml" "$out/$c.yaml"
done

# The spec's hash, kept on the service: unchanged, it rolls nothing.
spec_hash() { # rendered file
  yq 'del(.metadata.annotations."release.zitadel.com/spec") | ... comments=""' "$1" |
    sha256sum | cut -c1-16
}
for f in release-job "${components[@]}"; do
  hash="$(spec_hash "$out/$f.yaml")"
  yq -i ".metadata.annotations.\"release.zitadel.com/spec\" = \"$hash\"" "$out/$f.yaml"
done

if [ "$dry" = 1 ]; then
  echo "rendered into $out"
  for f in release-job "${components[@]}"; do
    echo "$f: $(yq '.metadata.annotations."release.zitadel.com/spec"' "$out/$f.yaml")"
  done
  cat "$RECORD"
  exit 0
fi

gc=(--project="$PROJECT" --region="$REGION" --quiet)
want_hash() { yq '.metadata.annotations."release.zitadel.com/spec"' "$out/$1.yaml"; }
reach=()
if [ -n "${CHECK_ADDRESS:-}" ]; then
  host="${URL#*://}"
  reach=(--resolve "${host%%/*}:443:${CHECK_ADDRESS}")
fi
smoke() { # when
  echo "checking $URL${CHECK_ADDRESS:+ at $CHECK_ADDRESS} ($1)"
  curl -fsS -o /dev/null --retry 5 --retry-all-errors --max-time 30 "${reach[@]}" "$URL/readyz"
  for path in /console/ /docs /; do
    curl -fsS -o /dev/null --retry 2 --retry-all-errors --max-time 30 "${reach[@]}" "$URL$path"
  done
}

# 3. A rollback: the server goes back to a commit older than the running
# one. Its migrations already ran, and the older server serves on the newer
# schema, as the migration rules keep it able to; past a contract step it
# cannot.
#
# The server is read as a list, so that no server (the environment's first
# deploy) reads as none and any other failure stops the deploy: this check
# and step 4's both need the answer.
server_state="$(gcloud run services list "${gc[@]}" --filter='metadata.name=server' --format=json | jq '.[0] // {}')"
serving="$(jq -r '.metadata.name // ""' <<<"$server_state")"
running="$(jq -r '.metadata.labels.commit // ""' <<<"$server_state")"
if [ -n "$running" ] && ! running="$(git rev-parse --verify --quiet "${running}^{commit}")"; then
  echo "the running server's commit label names no commit here: no rollback or contract check"
fi
rollback=0
if [ -n "$running" ] && [ "$running" != "${commit[server]}" ] &&
  git merge-base --is-ancestor "${commit[server]}" "$running"; then
  rollback=1
  echo "rolling the server back from $running to ${commit[server]}"
  blocked=()
  for f in $(git diff --name-only --diff-filter=A "${commit[server]}" "$running" -- "$migrations"); do
    if git show "$running:$f" | grep -qiE '^[[:space:]]*--[[:space:]]*contract:'; then
      blocked+=("$(basename "$f")")
    fi
  done
  if [ "${#blocked[@]}" -gt 0 ]; then
    echo "the database ran contract step(s) the older server may depend on: ${blocked[*]}" >&2
    if [ "${ALLOW_CONTRACT_ROLLBACK:-}" != 1 ]; then
      echo "restore the database to before them instead, or set ALLOW_CONTRACT_ROLLBACK=1 (README.md, Rollback)" >&2
      exit 65
    fi
  fi
fi

# 4. Migrate and seed with the server image the release rolls.
job_hash="$(gcloud run jobs describe release "${gc[@]}" \
  --format='value(metadata.annotations."release.zitadel.com/spec")' 2>/dev/null || true)"
case "${RELEASE_JOB:-auto}" in
  auto)
    run_job=0
    if [ "$rollback" = 0 ] && { [ "$(jq -r '.spec.template.spec.containers[0].image // ""' <<<"$server_state")" != "$SERVER_IMAGE" ] ||
      [ "$job_hash" != "$(want_hash release-job)" ]; }; then
      run_job=1
    fi ;;
  always) run_job=1 ;;
  skip) run_job=0 ;;
  *) echo "RELEASE_JOB is auto, always or skip" >&2; exit 64 ;;
esac
if [ "$run_job" = 0 ]; then
  echo "release job: not run (a rollback, or neither the server's image nor the job changes)"
else
  # The job's migrations run under the server that serves now, not the one
  # main's release file last named: a deploy that failed or was never
  # approved leaves the two apart. A contract step is safe only once that
  # server contains the commit its marker names.
  if [ "$rollback" = 0 ] && [ -n "$running" ] && [ "$running" != "${commit[server]}" ] &&
    ! node "$here/../../../scripts/check-migrations.mjs" --promotion "$running" "${commit[server]}"; then
    if [ "${CONTRACT_CHECK:-refuse}" != warn ]; then
      die "the server running here ($running) may still use what these migrations remove: deploy a release that contains the named commit first"
    fi
    echo "warning: the running server ($running) may fail until the new one has rolled (CONTRACT_CHECK=warn)" >&2
  fi
  echo "release job: migrating and seeding with $SERVER_IMAGE"
  gcloud run jobs replace "$out/release-job.yaml" "${gc[@]}"
  gcloud run jobs execute release "${gc[@]}" --wait
  if [ -n "$serving" ]; then
    smoke "the running release on the new schema"
  else
    echo "no server runs here yet: the environment's first deploy"
  fi
fi

# 5. Images production pins stay in the registry however old they get
# (deploy/cloud/base/release.tf). Not a component that follows a branch: it
# rolls with every build, and the tag would keep them all.
if [ -n "${KEEP_TAG_PREFIX:-}" ]; then
  for c in "${components[@]}"; do
    [[ "${follows[$c]}" != branch\ * ]] || continue
    name="${image[$c]%@*}" tag="${KEEP_TAG_PREFIX}-${commit[$c]}"
    gcloud artifacts docker tags add "${image[$c]}" "$name:$tag" --quiet 2>/dev/null ||
      [ "$(gcloud artifacts docker images describe "$name:$tag" --format='value(image_summary.digest)')" = "${image[$c]#*@}" ] ||
      die "$c: $name:$tag names another image"
  done
fi

# 6. Roll, server first: it serves what the release job migrated. The
# others do not depend on each other.
roll() { # component
  local c="$1" state healthy
  state="$(gcloud run services describe "$c" "${gc[@]}" --format=json 2>/dev/null || echo '{}')"
  healthy="$(jq -r '
    ([.status.conditions[]? | select(.type == "Ready")][0].status == "True")
    and (.status.latestReadyRevisionName == .status.latestCreatedRevisionName)
    and (([.status.traffic[]? | select(.latestRevision == true) | .percent] | add // 0) == 100)' <<<"$state")"
  if [ "$(jq -r '.metadata.annotations."release.zitadel.com/spec" // ""' <<<"$state")" = "$(want_hash "$c")" ]; then
    if [ "$healthy" = true ]; then
      echo "$c: unchanged"
      return 0
    fi
    # Same spec, but its newest revision failed: a new revision tries again.
    yq -i ".spec.template.metadata.annotations.\"release.zitadel.com/attempt\" = \"$(date -u +%Y%m%dT%H%M%SZ)\"" "$out/$c.yaml"
  fi
  echo "$c: rolling"
  gcloud run services replace "$out/$c.yaml" "${gc[@]}"
}
roll server
web=(cloud-functions docs website)
pids=()
for c in "${web[@]}"; do
  roll "$c" >"$out/roll-$c.log" 2>&1 &
  pids+=("$!")
done
failed=0
for i in "${!web[@]}"; do
  wait "${pids[$i]}" || failed=1
  cat "$out/roll-${web[$i]}.log"
done
[ "$failed" = 0 ] || die "a service failed to roll"

# 7. What serves is what the release names.
for c in "${components[@]}"; do
  state="$(gcloud run services describe "$c" "${gc[@]}" --format=json)"
  got="$(jq -r '.spec.template.spec.containers[0].image' <<<"$state")"
  ready="$(jq -r '[.status.conditions[] | select(.type == "Ready")][0].status' <<<"$state")"
  latest="$(jq -r '.status.latestReadyRevisionName == .status.latestCreatedRevisionName' <<<"$state")"
  traffic="$(jq -r '[.status.traffic[] | select(.latestRevision == true) | .percent] | add // 0' <<<"$state")"
  if [ "$got" != "${image[$c]}" ] || [ "$ready" != "True" ] || [ "$latest" != "true" ] || [ "$traffic" != "100" ]; then
    echo "$c: image $got (want ${image[$c]}), ready $ready, latest revision ready $latest, traffic on latest ${traffic}%" >&2
    failed=1
  else
    echo "$c: serves $(jq -r '.status.latestReadyRevisionName' <<<"$state") (${commit[$c]:0:12})"
  fi
done
[ "$failed" = 0 ] || exit 1
smoke "after the roll"
cat "$RECORD"
