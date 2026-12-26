#!/usr/bin/env bash
# Runs the OpenID conformance tests for clients against the web example of one
# library. The suite must already run (https://gitlab.com/openid/conformance-suite).
#
#   CONFORMANCE_SERVER=https://localhost.emobix.co.uk:8443 run.sh <command that starts the example>
#
# Set CONFORMANCE_TOKEN when the suite needs one. The example reads the ZITADEL_
# variables and listens on port 3000.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
plan_file="$here/plan.json"
server="${CONFORMANCE_SERVER:?set CONFORMANCE_SERVER}"
server="${server%/}"
[ "$#" -gt 0 ] || { echo "usage: $0 <command that starts the example>" >&2; exit 2; }

read_plan() { python3 -I -c 'import json,sys
value = json.load(open(sys.argv[1]))
for key in sys.argv[2].split("."):
    value = value[key]
print("\n".join(value) if isinstance(value, list) else value if isinstance(value, str) else json.dumps(value))' "$plan_file" "$1"; }

# The suite uses its own certificate on a local host.
api() {
  curl -sS --fail-with-body -k -H 'Content-Type: application/json' \
    ${CONFORMANCE_TOKEN:+-H "Authorization: Bearer $CONFORMANCE_TOKEN"} "$@"
}
field() { python3 -I -c 'import json,sys; print(json.load(sys.stdin).get(sys.argv[1]) or "")' "$1"; }

export ZITADEL_ISSUER="$server/test/a/$(read_plan alias)/"
export ZITADEL_CLIENT_ID="$(read_plan client.client_id)"
export ZITADEL_CLIENT_SECRET="$(read_plan client.client_secret)"
export ZITADEL_REDIRECT_URL="$(read_plan client.redirect_uri)"
export ZITADEL_SECRET="${ZITADEL_SECRET:-0123456789abcdef0123456789abcdef}"
export ZITADEL_SESSION_IDLE=3600 ZITADEL_SESSION_MAX=86400

app=""
jar="$(mktemp)"
stop_app() {
  if [ -n "$app" ]; then
    kill "$app" 2>/dev/null || true
    wait "$app" 2>/dev/null || true
    app=""
  fi
}
trap 'stop_app; rm -f "$jar"' EXIT

failed=0
variant="$(read_plan variant)"
body="$(python3 -I -c 'import json,sys
plan = json.load(open(sys.argv[1]))
print(json.dumps({"alias": plan["alias"], "description": "zitadel auth libraries", "client": plan["client"]}))' "$plan_file")"

for plan in $(read_plan plans); do
  created="$(api -X POST -G "$server/api/plan" --url-query "planName=$plan" --url-query "variant=$variant" --data-binary "$body")"
  id="$(printf '%s' "$created" | field id)"
  modules="$(printf '%s' "$created" | python3 -I -c 'import json,sys; print("\n".join(m["testModule"] for m in json.load(sys.stdin)["modules"]))')"
  for module in $modules; do
    run="$(api -X POST "$server/api/runner" --url-query "test=$module" --url-query "plan=$id" | field id)"
    api "$server/api/runner/$run/wait-state?states=WAITING,FINISHED&timeoutMs=30000" >/dev/null
    # A new process for each test, so that no cached keys or settings remain.
    "$@" &
    app=$!
    for _ in $(seq 1 100); do curl -s -o /dev/null http://localhost:3000/auth/callback && break; sleep 0.2; done
    : >"$jar"
    # A refused answer is what some tests expect, so a failure here is not one.
    curl -sS -k -L -c "$jar" -b "$jar" -o /dev/null http://localhost:3000/ || true
    case "$plan" in
      *logout*) curl -sS -k -L -c "$jar" -b "$jar" -o /dev/null -X POST -H 'Origin: http://localhost:3000' http://localhost:3000/auth/logout || true ;;
    esac
    api "$server/api/runner/$run/wait-state?states=FINISHED&timeoutMs=30000" >/dev/null || true
    result="$(api "$server/api/info/$run" | field result)"
    echo "$plan $module ${result:-NOT_FINISHED}"
    case "$result" in
      PASSED | WARNING | REVIEW | SKIPPED) ;;
      *) failed=1 ;;
    esac
    stop_app
  done
done
exit "$failed"
