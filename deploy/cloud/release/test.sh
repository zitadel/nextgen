#!/usr/bin/env bash
# Renders both environments' templates with deploy.sh's dry run, without
# git or a registry, and checks what a deploy decides from them:
#
#   - every template renders with each environment's values;
#   - a release that changes only the commit leaves every spec as it was,
#     so an unchanged image does not roll;
#   - another image changes the spec;
#   - release files that break the format are refused.
#
# CI runs it in the full-pr job; it needs mikefarah yq v4.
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
second="$(dry staging "$here/../staging/release.yaml" "$b" | hashes)"
[ "$first" = "$second" ] || fail "a new commit with the same images changed a spec:
$first
---
$second"
other="$(dry staging "$here/../staging/release.yaml" "$a" PLACEHOLDER_SALT=new | hashes)"
[ -z "$(comm -12 <(sort <<<"$first") <(sort <<<"$other"))" ] || fail "other images left a spec as it was"
yq -e '.components.server.commit == "'"$a"'" and .components.docs.follows == "branch main"' \
  "$tmp/out/release.resolved.yaml" >/dev/null || fail "the record does not name what deployed"

# Production names commits; its values render too.
cat >"$tmp/production.yaml" <<EOF
schema: 2
components:
  server: { commit: $a }
  cloud-functions: { commit: $a }
  docs: { branch: main }
  website: { commit: $b }
EOF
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

echo "release templates: ok"
