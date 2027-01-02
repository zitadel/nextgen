#!/usr/bin/env bash
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
origin="${APP_ORIGIN:-http://localhost:3000}"
mock_port="${MOCK_PORT:-8080}"
app_port=$(printf '%s' "$origin" | sed -E 's#^[a-zA-Z]+://[^/]*:([0-9]+).*$#\1#')
export MOCK_PORT="$mock_port"

compose() { docker compose -f "$here/compose.yaml" "$@" </dev/null; }

for port in "$app_port" "$mock_port"; do
  if curl -s -o /dev/null "http://localhost:$port/"; then
    echo "Port $port is busy. Stop the other server first." >&2
    exit 1
  fi
done

trap 'compose down >/dev/null 2>&1 || true' EXIT
trap 'exit 130' INT TERM

(cd "$root" && ./gradlew --no-daemon -q :example-web:installDist) </dev/null

compose up -d --wait mock >/dev/null

export ZITADEL_ISSUER="http://localhost:$mock_port/zitadel"
export ZITADEL_CLIENT_ID=web-example
export ZITADEL_CLIENT_SECRET=demo-secret
export APP_ORIGIN="$origin"
export ZITADEL_REDIRECT_URL="$origin/auth/callback"
export ZITADEL_SECRET=0123456789abcdef0123456789abcdef
export ZITADEL_SESSION_IDLE=3600
export ZITADEL_SESSION_MAX=86400

java -cp "$here/build/install/example-web/lib/*" com.zitadel.auth.example.WebAppKt &
app=$!
trap 'kill "$app" 2>/dev/null || true; compose down >/dev/null 2>&1 || true' EXIT
for _ in $(seq 30); do
  curl -s -o /dev/null "http://localhost:$app_port/" && break
  kill -0 "$app" 2>/dev/null || exit 1
  sleep 1
done
echo "Open $origin/ and log in with any name such as ada. Press Ctrl+C to stop."
wait "$app"
