#!/usr/bin/env bash
# Checks that the deployed bundle's traces and metrics reach CloudWatch: spans
# from all five services and metrics from the two in Go. Run it after
# smoke.sh, whose requests touch every service.
set -euo pipefail

region=eu-central-1

spans() {
  local id
  id="$(aws logs start-query --region "$region" --log-group-name aws/spans \
    --start-time "$(($(date +%s) - 300))" --end-time "$(date +%s)" \
    --query-string 'stats count(*) as spans, count_distinct(traceId) as traces by resource.attributes.service.name as service' \
    --query queryId --output text)"
  sleep 5
  aws logs get-query-results --region "$region" --query-id "$id" |
    jq -r '.results[] | map({(.field): .value}) | add | "\(.service) \(.spans) spans, \(.traces) traces"'
}

# A query has to name its metric: the router's requests, and the server's
# running password checks.
metrics() {
  local metric
  for metric in http.server.request.duration zitadel.password_hashing.in_flight; do
    curl -sS --fail-with-body --aws-sigv4 "aws:amz:$region:monitoring" \
      --user "$AWS_ACCESS_KEY_ID:$AWS_SECRET_ACCESS_KEY" -H "x-amz-security-token: $AWS_SESSION_TOKEN" \
      "https://monitoring.$region.amazonaws.com/api/v1/query" \
      --data-urlencode "query=count by (\"@resource.service.name\") ({\"$metric\"})" |
      jq -r --arg metric "$metric" '.data.result[]? | "\(.metric["@resource.service.name"]) \($metric) \(.value[1]) series"'
  done
}

# expect <signal> <service>...
expect() {
  local signal="$1" found=""
  shift
  for _ in $(seq 20); do
    found="$("$signal")"
    if [ "$(grep -oE '^zitadel\.[a-z-]+' <<<"$found" | sort -u | grep -cxFf <(printf '%s\n' "$@"))" = "$#" ]; then
      printf '%s:\n%s\n' "$signal" "$(sort <<<"$found")"
      return
    fi
    sleep 5
  done
  printf 'missing %s; want %s, got:\n%s\n' "$signal" "$*" "$found" >&2
  exit 1
}

expect spans zitadel.router zitadel.server zitadel.cloud-functions zitadel.docs zitadel.website
expect metrics zitadel.router zitadel.server
