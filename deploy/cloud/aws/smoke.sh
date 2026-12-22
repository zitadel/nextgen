#!/usr/bin/env bash
# Checks a running bundle from outside, at the address people use.
#
#   ADMIN_PASSWORD=... deploy/cloud/aws/smoke.sh <url>
#
# Every check runs; one that fails is printed, and the script then exits 1.
set -uo pipefail

url="${1%/}"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
failed=0

check() { # name wanted got
  if [[ "$3" == $2 ]]; then
    echo "ok    $1"
  else
    echo "FAIL  $1: got '$3', want '$2'"
    failed=1
  fi
}
get() { # curl arguments: the headers in $out/head, the body in $out/body
  curl -sS --max-time 30 -D "$out/head" -o "$out/body" "$@"
}
header() {
  tr -d '\r' <"$out/head" | awk -v name="$1:" 'tolower($1) == name { $1 = ""; print substr($0, 2) }' | tail -1
}
status() { awk '/^HTTP/ { code = $2 } END { print code }' "$out/head"; }

curl -fsS -o /dev/null --retry 60 --retry-delay 5 --retry-all-errors --max-time 30 "$url/readyz" || exit 1

for path in /readyz /console/ /docs / /changelog; do
  for _ in 1 2 3 4 5 6; do
    get "$url$path"
    [ "$(status)" = 200 ] && break
    sleep 5
  done
  check "GET $path" 200 "$(status)"
done

# One address, two representations: a cache that ignores Accept hands one
# reader the other's copy. Twice each, so the second answer is the cache's.
for _ in 1 2; do
  get -H 'Accept: text/markdown' "$url/docs"
  check "docs as Markdown" 'text/markdown*' "$(header content-type)"
  get -H 'Accept: text/html' "$url/docs"
  check "docs as HTML" 'text/html*' "$(header content-type)"
done

get -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' "$url/docs/api/mcp" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}'
check "POST to the docs' MCP server" 200 "$(status)"

for page in / /docs /console/; do
  get -H 'Accept: text/html' "$url$page"
  asset="$(grep -oE '/(docs/_next|_next|console/assets)[^"?\\]*\.js' "$out/body" | head -1)"
  get "$url$asset"
  get "$url$asset"
  check "script of $page (${asset:-none})" 200 "$(status)"
  check "script of $page is cacheable" '*immutable*' "$(header cache-control)"
  if [ -n "$(header x-amz-cf-id)" ]; then
    check "script of $page comes from CloudFront's cache" 'Hit from cloudfront' "$(header x-cache)"
  fi
done

get "$url/cloud/api/none"
check "cloud-functions answers" cloud.not_found "$(jq -r .error.code "$out/body")"

# The server names itself by the address and scheme the browser used.
get "$url/.well-known/oauth-authorization-server/oauth"
check "the OAuth issuer's origin" "$url*" "$(jq -r .issuer "$out/body")"

# The root admin signs in with a password, step by step as the console does.
step() { # path body
  get -b "$out/jar" -c "$out/jar" -H 'Content-Type: application/json' -H "Origin: $url" "$url/platform/flows$1" -d "$2"
}
step "" '{"purpose":"login"}'
flow="$(jq -r .id "$out/body")"
step "/$flow/submit" '{"action":"submit","fields":{"email":"admin@zitadel.com"}}'
step "/$flow/submit" "$(jq -n --arg password "$ADMIN_PASSWORD" '{action: "submit", fields: {"x-auth-methods#password": $password}}')"
check "password sign-in" done "$(jq -r '.step.name // .code' "$out/body")"

exit "$failed"
