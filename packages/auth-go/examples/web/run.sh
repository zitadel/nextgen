#!/usr/bin/env bash
# Starts the mock login server and this application, and stops both at the end.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
app=

compose() { docker compose -p zitadel-example-go -f "$here/compose.yaml" "$@" </dev/null; }

for port in 3000 8080; do
  if curl -s -o /dev/null "http://localhost:$port/"; then
    echo "Port $port is busy. Stop the other server first." >&2
    exit 1
  fi
done

trap 'compose down >/dev/null 2>&1 || true' EXIT
trap 'exit 0' INT TERM

echo "Starting the login server..."
compose up -d --wait mock >/dev/null 2>&1

# Test values that work only with the mock.
export ZITADEL_ISSUER=http://localhost:8080/zitadel
export ZITADEL_CLIENT_ID=web-example
export ZITADEL_CLIENT_SECRET=demo-secret
export ZITADEL_REDIRECT_URL=http://localhost:3000/auth/callback
ZITADEL_SECRET=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
export ZITADEL_SECRET
export ZITADEL_SESSION_IDLE=3600
export ZITADEL_SESSION_MAX=86400

cd "$here"
GOWORK=off go run . &
app=$!
trap 'kill "$app" 2>/dev/null || true; compose down >/dev/null 2>&1 || true' EXIT
echo "Open http://localhost:3000/ and log in with any name. Press Ctrl+C to stop."
wait "$app"
