#!/usr/bin/env bash
# Starts the mock login server and the web application on http://localhost:3000. Ctrl+C stops both.
# The values are test values that work only with the mock.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
compose() { docker compose -f "$here/compose.yaml" "$@"; }
trap 'compose down' EXIT
trap 'exit 0' INT TERM

compose up -d --wait mock
cd "$here"
ZITADEL_ISSUER=http://localhost:8080/zitadel \
ZITADEL_CLIENT_ID=web-example \
ZITADEL_CLIENT_SECRET=demo-secret \
ZITADEL_REDIRECT_URL=http://localhost:3000/auth/callback \
ZITADEL_SECRET=0123456789abcdef0123456789abcdef \
ZITADEL_SESSION_IDLE=3600 \
ZITADEL_SESSION_MAX=86400 \
uv run --all-extras python main.py
