#!/usr/bin/env bash
# Starts the mock login server and this application, and stops both at the end.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
packages=$(cd "$here/../../.." && pwd)
app=

compose() { docker compose -p zitadel-web-example -f "$packages/auth-testdata/demo/compose.yaml" "$@" </dev/null; }

for port in 3000 8080; do
  if curl -s -o /dev/null "http://localhost:$port/"; then
    echo "Port $port is busy. Stop the other server first." >&2
    exit 1
  fi
done

stop() {
  if [ -n "$app" ]; then
    kill "$app" 2>/dev/null || true
    wait "$app" 2>/dev/null || true
  fi
  compose down >/dev/null 2>&1 || true
}
trap stop EXIT
trap 'exit 130' INT TERM

echo "Building the library..."
(cd "$packages/.." && pnpm install --silent && pnpm turbo run build --filter=@zitadel/auth >/dev/null) </dev/null

echo "Starting the login server..."
compose up -d --wait mock >/dev/null 2>&1
for _ in $(seq 60); do
  curl -sf -o /dev/null http://localhost:8080/zitadel/.well-known/openid-configuration && break
  sleep 1
done

# Test values that work only with the mock.
export ZITADEL_ISSUER=http://localhost:8080/zitadel
export ZITADEL_CLIENT_ID=web-example
export ZITADEL_CLIENT_SECRET=demo-secret
export ZITADEL_REDIRECT_URL=http://localhost:3000/auth/callback
ZITADEL_SECRET=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
export ZITADEL_SECRET
export ZITADEL_SESSION_IDLE=3600
export ZITADEL_SESSION_MAX=7200

cd "$here"
node src/main.ts &
app=$!
for _ in $(seq 30); do
  curl -s -o /dev/null http://localhost:3000/ && break
  kill -0 "$app" 2>/dev/null || exit 1
  sleep 1
done
echo "Open http://localhost:3000/ and log in with any name. Press Ctrl+C to stop."
wait "$app"
