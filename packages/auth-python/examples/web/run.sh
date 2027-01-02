#!/usr/bin/env bash
# Starts the mock login server and the web application, and stops both at the end.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
app_origin=${APP_ORIGIN:-http://localhost:3000}
mock_port=${MOCK_PORT:-8080}
export MOCK_PORT=$mock_port

case $app_origin in
  https://*) default_port=443 ;;
  *) default_port=80 ;;
esac
authority=${app_origin#*://}
authority=${authority%%/*}
app_port=${authority##*:}
if [ "$app_port" = "$authority" ]; then
  app_port=$default_port
fi

compose() { docker compose -f "$here/compose.yaml" "$@" </dev/null; }

for port in "$app_port" "$mock_port"; do
  if curl -s -o /dev/null "http://localhost:$port/"; then
    echo "Port $port is busy. Stop the other server first, or set APP_ORIGIN and MOCK_PORT." >&2
    exit 1
  fi
done

stop() {
  compose down >/dev/null 2>&1 || true
}
trap stop EXIT
trap 'exit 130' INT TERM

echo "Starting the login server on port $mock_port..."
compose up -d --wait mock >/dev/null
ready=
for _ in $(seq 60); do
  if curl -sf -o /dev/null "http://localhost:$mock_port/zitadel/.well-known/openid-configuration"; then
    ready=1
    break
  fi
  sleep 1
done
if [ -z "$ready" ]; then
  echo "The login server did not answer on port $mock_port." >&2
  exit 1
fi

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
echo "Open $app_origin and log in with any name. Press Ctrl+C to stop."
uv run --all-extras python main.py
