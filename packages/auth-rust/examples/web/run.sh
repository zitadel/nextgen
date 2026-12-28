#!/usr/bin/env bash
# Starts the mock login server and this application, and stops both at the end.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)

compose() { docker compose -p zitadel-example-rust -f "$here/compose.yaml" "$@" </dev/null; }

stop() { compose down >/dev/null 2>&1 || true; }
trap stop EXIT
trap 'exit 0' INT TERM

echo "Starting the login server..."
compose up -d --wait mock >/dev/null

# Test values that work only with the mock.
export ZITADEL_ISSUER=http://localhost:8080/zitadel
export ZITADEL_CLIENT_ID=web-example
export ZITADEL_CLIENT_SECRET=demo-secret
export ZITADEL_REDIRECT_URL=http://localhost:3000/auth/callback
export ZITADEL_SECRET=0123456789abcdef0123456789abcdef
export ZITADEL_SESSION_IDLE=3600
export ZITADEL_SESSION_MAX=86400

cd "$here"
echo "Open http://localhost:3000/ and log in with any name. Press Ctrl+C to stop."
cargo run
