#!/usr/bin/env bash
# Tests deploy.sh without Google Cloud.
#
# The dry run, without git or a registry:
#   - every template renders with each environment's values;
#   - the same release renders the same specs, so an unchanged service does
#     not roll, and another commit changes them;
#   - release files that break the format are refused.
#
# The deploy itself, in a throwaway repository, against stand-ins for
# gcloud and curl that keep Cloud Run's state in files:
#   - an environment's first deploy, and the same release again;
#   - a contract step the running server is not ready for;
#   - a component that follows main takes what staging deployed for it;
#   - a rollback, and a rollback past a contract step.
#
# CI runs it in the full-pr job; it needs mikefarah yq v4, jq, git and node.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
a="$(printf 'a%.0s' {1..40})" b="$(printf 'b%.0s' {1..40})"

dry() { # env release main-head [extra env...]
  local env="$1" release="$2" head="$3"
  shift 3
  env DRY_RUN=1 PLACEHOLDER_IMAGES=1 TEMPLATES="$here" MAIN_HEAD="$head" OUT_DIR="$tmp/out" "$@" \
    "$here/deploy.sh" "$env" "$release"
}
hashes() { # deploy.sh's output -> "name: hash" lines
  grep -E '^(release-job|server|cloud-functions|docs|website): [0-9a-f]{16}$'
}
fail() { echo "FAIL: $*" >&2; exit 1; }

# Staging follows main.
first="$(dry staging "$here/../staging/release.yaml" "$a" | hashes)"
[ "$(wc -l <<<"$first")" = 5 ] || fail "staging rendered $(wc -l <<<"$first") specs, want 5"
again="$(dry staging "$here/../staging/release.yaml" "$a" | hashes)"
[ "$first" = "$again" ] || fail "the same release rendered another spec, so an unchanged service would roll:
$first
---
$again"
other="$(dry staging "$here/../staging/release.yaml" "$b" | hashes)"
[ -z "$(comm -12 <(sort <<<"$first") <(sort <<<"$other"))" ] || fail "another commit left a spec as it was"
yq -e '.components.server.commit == "'"$b"'" and .components.docs.follows == "branch main"' \
  "$tmp/out/release.resolved.yaml" >/dev/null || fail "the record does not name what deployed"

# Production names commits; its values render too.
cat >"$tmp/production.yaml" <<YAML
schema: 2
components:
  server: { commit: $a }
  cloud-functions: { commit: $a }
  docs: { branch: main }
  website: { commit: $b }
YAML
dry production "$tmp/production.yaml" "$b" | hashes >/dev/null
grep -q 'key: "1"' "$tmp/out/server.yaml" || fail "production's server does not pin its secrets"
grep -q 'production-db-migrator-url' "$tmp/out/release-job.yaml" || fail "the release job lacks the migrator's URL"
! grep -q 'db-migrator-url' "$tmp/out/server.yaml" || fail "the serving server holds the migrator's URL"

# Files deploy.sh refuses.
refuse() { # name, release body
  printf '%s\n' "$2" >"$tmp/bad.yaml"
  if dry staging "$tmp/bad.yaml" "$a" >/dev/null 2>&1; then fail "accepted $1"; fi
}
refuse "schema 1" "schema: 1
components: {}"
refuse "a missing component" "schema: 2
components: { server: { branch: main }, cloud-functions: { branch: main }, docs: { branch: main } }"
refuse "an unknown component" "schema: 2
components: { server: { branch: main }, cloud-functions: { branch: main }, docs: { branch: main }, website: { branch: main }, api: { branch: main } }"
refuse "two refs for one component" "schema: 2
components: { server: { branch: main, commit: $a }, cloud-functions: { branch: main }, docs: { branch: main }, website: { branch: main } }"
refuse "a branch other than main" "schema: 2
components: { server: { branch: next }, cloud-functions: { branch: main }, docs: { branch: main }, website: { branch: main } }"
refuse "a short commit" "schema: 2
components: { server: { commit: abc123 }, cloud-functions: { branch: main }, docs: { branch: main }, website: { branch: main } }"
if PLACEHOLDER_IMAGES=1 "$here/deploy.sh" staging "$here/../staging/release.yaml" >/dev/null 2>&1; then
  fail "placeholder images outside a dry run"
fi

# The deploy itself. A repository of three commits on main: h0, h1 with a
# migration that adds a table, h2 with the contract step that drops it,
# safe once the server runs h1.
repo="$tmp/repo" migrations=apps/api/internal/storage/dialect/postgres/migration/sql
mkdir -p "$repo/deploy/cloud" "$repo/scripts" "$repo/$migrations"
cp -R "$here" "$here/../staging" "$here/../production" "$repo/deploy/cloud/"
cp "$here/../../../scripts/check-migrations.mjs" "$repo/scripts/"
git -C "$repo" init -q -b main
commit() { # message -> the new commit
  git -C "$repo" add -A
  git -C "$repo" -c user.name=test -c user.email=test@example.com commit -q -m "$1"
  git -C "$repo" rev-parse HEAD
}
h0="$(commit "h0")"
printf -- '-- +goose Up\nCREATE TABLE zitadel_nextgen.things (id TEXT);\n' >"$repo/$migrations/000900_things.sql"
h1="$(commit "h1: add things")"
printf -- '-- +goose Up\n-- contract: unused since %s nothing reads things\nDROP TABLE zitadel_nextgen.things;\n' "$h1" \
  >"$repo/$migrations/000901_drop_things.sql"
h2="$(commit "h2: drop things")"

# Cloud Run's state is a file per service; what changed it goes to events.
mkdir "$tmp/bin"
cat >"$tmp/bin/gcloud" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
S="$FAKE_STATE"
case "$1 $2 $3 ${4:-}" in
  "artifacts docker images describe")
    [ ! -f "$S/registry-down" ] || { echo "ERROR: the registry refused" >&2; exit 1; }
    echo "sha256:$(printf '%s' "$5" | sha256sum | cut -c1-64)" ;;
  "artifacts docker tags add") tag="${6##*/}"; echo "kept ${tag%%:*}" >>"$S/events"; echo "$tag" >>"$S/tags" ;;
  "run services list "*) if [ -f "$S/server.json" ]; then jq -s . "$S/server.json"; else echo '[]'; fi ;;
  "run services describe "*) cat "$S/$4.json" ;;
  "run jobs describe "*) cat "$S/job-hash" ;;
  "run jobs replace "*) yq '.metadata.annotations."release.zitadel.com/spec"' "$4" >"$S/job-hash" ;;
  "run jobs execute "*) echo "job" >>"$S/events" ;;
  "run services replace "*)
    name="$(yq '.metadata.name' "$4")"
    echo "rolled $name" >>"$S/events"
    yq -o=json '{"metadata": {"name": .metadata.name, "labels": .metadata.labels, "annotations": .metadata.annotations},
      "spec": {"template": {"spec": {"containers": [{"image": .spec.template.spec.containers[0].image}]}}},
      "status": {"conditions": [{"type": "Ready", "status": "True"}], "latestReadyRevisionName": "r", "latestCreatedRevisionName": "r",
        "traffic": [{"latestRevision": true, "percent": 100}]}}' "$4" >"$S/$name.json" ;;
  *) echo "the stand-in gcloud does not know: $*" >&2; exit 2 ;;
esac
FAKE
# Nothing answers before a server exists.
cat >"$tmp/bin/curl" <<'FAKE'
#!/usr/bin/env bash
echo "$*" >>"$FAKE_STATE/curl"
[ -f "$FAKE_STATE/server.json" ]
FAKE
chmod +x "$tmp/bin/gcloud" "$tmp/bin/curl"

export FAKE_STATE="$tmp/state"
mkdir "$FAKE_STATE"
# Staging holds the website at h0 whatever main's newest build is.
printf 'components:\n  website: { commit: %s }\n' "$h0" >"$tmp/staged.yaml"
release() { # server's commit -> production's file: three pins, the website follows main
  printf 'schema: 2\ncomponents:\n  server: { commit: %s }\n  cloud-functions: { commit: %s }\n  docs: { commit: %s }\n  website: { branch: main }\n' \
    "$1" "$1" "$1" >"$tmp/live.yaml"
}
deploy() { # server's commit [extra env...] -> deploy.sh's exit code; its output in $tmp/log, what it changed in events
  release "$1"
  shift
  : >"$FAKE_STATE/events"
  (cd "$repo" && env PATH="$tmp/bin:$PATH" MAIN_REF=main MAIN_HEAD="$h2" STAGED_RECORD="$tmp/staged.yaml" \
    OUT_DIR="$tmp/live" "$@" deploy/cloud/release/deploy.sh production "$tmp/live.yaml") >"$tmp/log" 2>&1
}
web='^rolled (cloud-functions|docs|website)$'
events() { # in order; the three that roll side by side, sorted
  { grep -vE "$web" "$FAKE_STATE/events" || true; grep -E "$web" "$FAKE_STATE/events" | sort || true; } | paste -sd, -
}
expect() { # what, exit code, events
  [ "$2" = "$code" ] && [ "$3" = "$(events)" ] ||
    fail "$1: exit $code and '$(events)', want exit $2 and '$3':
$(cat "$tmp/log")"
}
# Production keeps what it pins, not the website that follows main.
kept="kept server,kept cloud-functions,kept docs" pinned="rolled server,rolled cloud-functions,rolled docs"

code=0; deploy "$h0" CHECK_ADDRESS=192.0.2.1 || code=$?
expect "an environment's first deploy" 0 "job,$kept,$pinned,rolled website"
grep -q -- '--resolve zitadel.ai:443:192.0.2.1' "$FAKE_STATE/curl" || fail "CHECK_ADDRESS did not reach curl"
grep -qx "server:prod-$h0" "$FAKE_STATE/tags" || fail "the server's image is not tagged prod-<commit>"
yq -e '.components.website.commit == "'"$h0"'"' "$tmp/live/release.resolved.yaml" >/dev/null ||
  fail "the website follows main but did not take the commit staging holds it at"

code=0; deploy "$h0" || code=$?
expect "the same release again" 0 "$kept"

code=0; deploy "$h2" || code=$?
expect "a contract step the running server is not ready for" 65 ""
cp -R "$FAKE_STATE" "$tmp/state-warn"
code=0; FAKE_STATE="$tmp/state-warn" deploy "$h2" CONTRACT_CHECK=warn || code=$?
if [ "$code" != 0 ] || ! grep -q '^job$' "$tmp/state-warn/events"; then
  fail "CONTRACT_CHECK=warn did not deploy: $(cat "$tmp/log")"
fi

code=0; deploy "$h1" || code=$?
expect "a release; the website stays where staging holds it" 0 "job,$kept,$pinned"

code=0; deploy "$h2" || code=$?
expect "the contract step once the server runs h1" 0 "job,$kept,$pinned"

code=0; deploy "$h1" || code=$?
expect "a rollback past a contract step" 65 ""
code=0; deploy "$h1" ALLOW_CONTRACT_ROLLBACK=1 || code=$?
expect "that rollback, allowed: no release job" 0 "$kept,$pinned"

touch "$FAKE_STATE/registry-down"
code=0; deploy "$h2" || code=$?
expect "a registry that does not answer" 65 ""
grep -q 'the registry refused' "$tmp/log" || fail "the registry's own error is not shown: $(cat "$tmp/log")"

echo "release templates and deploy script: ok"
