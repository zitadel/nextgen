#!/usr/bin/env bash
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
export APP_ORIGIN=${APP_ORIGIN:-http://localhost:3000}
export MOCK_PORT=${MOCK_PORT:-8080}
hostport=${APP_ORIGIN#*://}
hostport=${hostport%%/*}
app_port=${hostport##*:}
app=

compose() { docker compose -f "$here/compose.yaml" "$@" </dev/null; }

for url in "http://localhost:$app_port/" "http://localhost:$MOCK_PORT/"; do
  if curl -s -o /dev/null "$url"; then
    echo "Port of $url is busy. Stop the other server first." >&2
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

echo "Installing the library..."
(cd "$here" && composer install --quiet --no-interaction) </dev/null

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
php -S "$hostport" -t public public/index.php &
app=$!
for _ in $(seq 30); do
  curl -s -o /dev/null "$APP_ORIGIN/" && break
  kill -0 "$app" 2>/dev/null || exit 1
  sleep 1
done
echo "Open $APP_ORIGIN/ and log in with any name such as ada. Press Ctrl+C to stop."
wait "$app"
