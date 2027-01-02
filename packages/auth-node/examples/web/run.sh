#!/usr/bin/env bash
# Starts the mock login server and this application, and stops both at the end.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
packages=$(cd "$here/../../.." && pwd)
app=
app_origin=${APP_ORIGIN:-http://localhost:3000}
mock_port=${MOCK_PORT:-8080}
export MOCK_PORT=$mock_port

app_port=$(node -e 'const url = new URL(process.argv[1]); console.log(url.port || (url.protocol === "https:" ? 443 : 80))' "$app_origin")

compose() { docker compose -f "$here/compose.yaml" "$@" </dev/null; }

for port in "$app_port" "$mock_port"; do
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

echo "Starting the login server on port $mock_port..."
compose up -d --wait mock >/dev/null 2>&1
for _ in $(seq 60); do
  curl -sf -o /dev/null "http://localhost:$mock_port/zitadel/.well-known/openid-configuration" && break
  sleep 1
done

# Test values that work only with the mock.
export APP_ORIGIN=$app_origin
export ZITADEL_ISSUER="http://localhost:$mock_port/zitadel"
export ZITADEL_CLIENT_ID=web-example
export ZITADEL_CLIENT_SECRET=demo-secret
export ZITADEL_REDIRECT_URL="$app_origin/auth/callback"
export ZITADEL_SECRET=0123456789abcdef0123456789abcdef
export ZITADEL_SESSION_IDLE=3600
export ZITADEL_SESSION_MAX=86400

cd "$here"
node src/main.ts &
app=$!
for _ in $(seq 30); do
  curl -s -o /dev/null "$app_origin/" && break
  kill -0 "$app" 2>/dev/null || exit 1
  sleep 1
done
echo "Open $app_origin/ and log in with any name. Press Ctrl+C to stop."
wait "$app"
