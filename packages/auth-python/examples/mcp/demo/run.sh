#!/usr/bin/env bash
# Starts the to-do demo with the Python MCP server, and stops all of it at the end.
# Usage: run.sh <python> <demo|serve|check>
set -euo pipefail

language=${1:?language}
mode=${2:?mode}
here=$(cd "$(dirname "$0")" && pwd)
package=$(cd "$here/../../.." && pwd)
work=$(mktemp -d)
server=

if [ "$language" != python ]; then
  echo "Unknown language: $language" >&2
  exit 1
fi

# No command but the walkthrough reads the keyboard.
compose() { docker compose -f "$here/compose.yaml" "$@" </dev/null; }

if curl -s -o /dev/null http://localhost:3002/mcp; then
  echo "Port 3002 is busy. Stop the other server first." >&2
  exit 1
fi

stop() {
  if [ -n "$server" ]; then
    kill -- "-$server" 2>/dev/null || true
    wait "$server" 2>/dev/null || true
  fi
  compose down >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap stop EXIT
trap 'exit 130' INT TERM

export ZITADEL_ISSUER=http://localhost:8080/zitadel
export ZITADEL_CLIENT_ID=todo-server
export ZITADEL_CLIENT_SECRET=demo-secret

echo "Installing the Python server..."
(cd "$package" && uv sync -q --all-extras) </dev/null

echo "Starting the login server and OpenFGA..."
compose up -d --wait >"$work/compose.log" 2>&1 || { cat "$work/compose.log" >&2; exit 1; }
# The login server has no health check, so wait until it answers.
for _ in $(seq 60); do curl -sf -o /dev/null "$ZITADEL_ISSUER/.well-known/openid-configuration" && break; sleep 1; done
AUTHZEN_ENDPOINT=$(compose run --rm -T seed 2>"$work/seed.log") || { cat "$work/seed.log" >&2; exit 1; }
export AUTHZEN_ENDPOINT

echo "Starting the MCP server..."
set -m
(cd "$package" && exec uv run -q --all-extras python examples/mcp/main.py) >"$work/server.log" 2>&1 &
server=$!
set +m

for _ in $(seq 60); do
  curl -s -o /dev/null http://localhost:3002/mcp && break
  kill -0 "$server" 2>/dev/null || break
  sleep 1
done
curl -s -o /dev/null http://localhost:3002/mcp || { cat "$work/server.log" >&2; exit 1; }

case $mode in
  demo) python3 "$here/todo.py" walk ;;
  check) python3 "$here/todo.py" ;;
  serve)
    echo "Ready at http://localhost:3002/mcp. Press Ctrl+C to stop."
    wait "$server"
    ;;
  *) echo "Unknown mode: $mode" >&2 && exit 1 ;;
esac
