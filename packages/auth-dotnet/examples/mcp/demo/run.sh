#!/usr/bin/env bash
# Starts the to-do demo with the MCP server of one language, and stops all of it at the end.
# Usage: run.sh <go|rust|php|node|java|dotnet|swift|python> <demo|serve|check>
set -euo pipefail

language=${1:?language}
mode=${2:?mode}
here=$(cd "$(dirname "$0")" && pwd)
packages=$(cd "$here/../../../.." && pwd)
work=$(mktemp -d)
server=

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

echo "Building the $language server..."
case $language in
  go) (cd "$packages/auth-go/examples" && GOWORK=off go build -o "$work/server" ./mcp) ;;
  rust) (cd "$packages/auth-rust" && cargo build -q -p zitadel-auth-example-mcp) ;;
  php) (cd "$packages/auth-php/examples/mcp" && composer install -q --no-interaction) ;;
  node) (cd "$packages/.." && pnpm install --silent && pnpm turbo run build --filter=@zitadel/auth >/dev/null) ;;
  java) (cd "$packages/auth-java" && mvn -B -q package -DskipTests) ;;
  dotnet) dotnet build -c Release "$packages/auth-dotnet/examples/mcp" -o "$work/app" >/dev/null ;;
  swift) (cd "$packages/auth-swift/examples/mcp" && swift build -q) ;;
  python) (cd "$packages/auth-python" && uv sync -q --all-extras) ;;
  *) echo "Unknown language: $language" >&2 && exit 1 ;;
esac </dev/null

echo "Starting the login server and OpenFGA..."
compose up -d --wait >"$work/compose.log" 2>&1 || { cat "$work/compose.log" >&2; exit 1; }
# The login server has no health check, so wait until it answers.
for _ in $(seq 60); do curl -sf -o /dev/null "$ZITADEL_ISSUER/.well-known/openid-configuration" && break; sleep 1; done
AUTHZEN_ENDPOINT=$(compose run --rm -T seed 2>"$work/seed.log") || { cat "$work/seed.log" >&2; exit 1; }
export AUTHZEN_ENDPOINT

echo "Starting the MCP server..."
set -m
case $language in
  go) "$work/server" >"$work/server.log" 2>&1 & ;;
  rust) (cd "$packages/auth-rust" && exec cargo run -q -p zitadel-auth-example-mcp) >"$work/server.log" 2>&1 & ;;
  php) (cd "$packages/auth-php/examples/mcp" && exec php -S localhost:3002 public/index.php) >"$work/server.log" 2>&1 & ;;
  node) (cd "$packages/auth-node/examples/mcp" && exec node --env-file-if-exists=.env src/main.ts) >"$work/server.log" 2>&1 & ;;
  java) (cd "$packages/auth-java/examples/mcp" && exec java -cp "target/classes:target/dependency/*" com.zitadel.auth.example.TodoServer) >"$work/server.log" 2>&1 & ;;
  dotnet) (cd "$work/app" && exec dotnet mcp.dll) >"$work/server.log" 2>&1 & ;;
  swift) (cd "$packages/auth-swift/examples/mcp" && exec "$(swift build --show-bin-path)/TodoServer") >"$work/server.log" 2>&1 & ;;
  python) (cd "$packages/auth-python" && exec uv run -q --all-extras python examples/mcp/main.py) >"$work/server.log" 2>&1 & ;;
esac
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
