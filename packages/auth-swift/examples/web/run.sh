#!/usr/bin/env bash
# Starts the mock login server and this application, and stops both at the end.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
origin="${APP_ORIGIN:-http://localhost:3000}"
mock_port="${MOCK_PORT:-8080}"

compose() { docker compose -f "$here/compose.yaml" "$@"; }

trap 'compose down >/dev/null 2>&1 || true' EXIT
trap 'exit 130' INT TERM

MOCK_PORT="$mock_port" compose up -d --wait mock

# Test values that work only with the mock.
export ZITADEL_ISSUER="http://localhost:$mock_port/zitadel"
export ZITADEL_CLIENT_ID=web-example
export ZITADEL_CLIENT_SECRET=demo-secret
export APP_ORIGIN="$origin"
export ZITADEL_REDIRECT_URL="$origin/auth/callback"
export ZITADEL_SECRET=0123456789abcdef0123456789abcdef
export ZITADEL_SESSION_IDLE=3600
export ZITADEL_SESSION_MAX=86400

swift run --package-path "$here/.." web
