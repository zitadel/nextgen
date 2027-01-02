#!/usr/bin/env bash
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)

export APP_ORIGIN="${APP_ORIGIN:-http://localhost:3000}"
export MOCK_PORT="${MOCK_PORT:-8080}"
app_port=$(printf '%s\n' "$APP_ORIGIN" | sed -E 's#^https?://[^/:]+:([0-9]+).*$#\1#; t; s#.*#80#')

compose() { docker compose -p zitadel-example-java -f "$here/compose.yaml" "$@" </dev/null; }

for port in "$app_port" "$MOCK_PORT"; do
  if curl -s -o /dev/null "http://localhost:$port/"; then
    echo "Port $port is busy. Stop the other server first." >&2
    exit 1
  fi
done

trap 'compose down >/dev/null 2>&1 || true' EXIT
trap 'exit 130' INT TERM

echo "Building the library..."
(cd "$root" && mvn -B -q package -DskipTests) </dev/null

echo "Starting the login server..."
compose up -d --wait mock >/dev/null 2>&1
for _ in $(seq 60); do
  curl -sf -o /dev/null "http://localhost:$MOCK_PORT/zitadel/.well-known/openid-configuration" && break
  sleep 1
done

export ZITADEL_ISSUER="http://localhost:$MOCK_PORT/zitadel"
export ZITADEL_CLIENT_ID=web-example
export ZITADEL_CLIENT_SECRET=demo-secret
export ZITADEL_REDIRECT_URL="$APP_ORIGIN/auth/callback"
export ZITADEL_SECRET=0123456789abcdef0123456789abcdef
export ZITADEL_SESSION_IDLE=3600
export ZITADEL_SESSION_MAX=86400

cd "$here"
java -cp "target/classes:target/dependency/*" com.zitadel.auth.example.WebApp &
app=$!
trap 'kill "$app" 2>/dev/null || true; compose down >/dev/null 2>&1 || true' EXIT
for _ in $(seq 30); do
  curl -s -o /dev/null "$APP_ORIGIN/" && break
  kill -0 "$app" 2>/dev/null || exit 1
  sleep 1
done
echo "Open $APP_ORIGIN/ and log in with any name. Press Ctrl+C to stop."
wait "$app"
