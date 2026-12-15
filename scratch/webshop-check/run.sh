#!/usr/bin/env bash
# Builds a small Next.js webshop against Zitadel from this checkout and checks
# sign-up, sign-out and sign-in in a headless browser.
#   scratch/webshop-check/run.sh local <workdir>   # local server (SQLite), started in <workdir>/shop
#   scratch/webshop-check/run.sh cloud <workdir>   # https://preview.zitadel.com (CLI default)
set -euo pipefail
MODE=${1:?local|cloud}; WORK=${2:?workdir}
HERE=$(cd "$(dirname "$0")" && pwd); REPO=$(cd "$HERE/../.." && pwd)
CLI=(node "$REPO/scripts/run-cli.mjs")
SERVER_FLAG=(); [ "$MODE" = local ] && SERVER_FLAG=(--server local)
export COREPACK_ENABLE_STRICT=0
mkdir -p "$WORK"; WORK=$(cd "$WORK" && pwd)
step() { printf '\n==== %s\n' "$*"; }

step "commit under test"; git -C "$REPO" log --oneline -1

step "pack the SDK packages from this checkout"
(cd "$REPO" && npx turbo run build --filter=@zitadel/sdk-next... --output-logs=errors-only)
mkdir -p "$WORK/tarballs"
for p in api config components design-tokens sdk-core sdk-react sdk-next; do
  (cd "$REPO/packages/$p" && f=$(pnpm pack --pack-destination "$WORK/tarballs" | tail -1) && mv "$f" "$WORK/tarballs/zitadel-$p.tgz")
done

step "copy the shop"
rm -rf "$WORK/shop"; cp -R "$HERE/shop" "$WORK/shop"; cd "$WORK/shop"
sed -i.bak "s#__TARBALLS__#$WORK/tarballs#g" package.json pnpm-workspace.yaml && rm -f *.bak
git init -q && git add -A && git -c user.email=check@example.com -c user.name=check commit -qm shop

if [ "$MODE" = local ]; then step "zitadel start"; "${CLI[@]}" start --non-interactive --json | sed -n '/^{/,$p'; fi

step "zitadel project create"
"${CLI[@]}" project create --origin http://localhost:3000 ${SERVER_FLAG[@]+"${SERVER_FLAG[@]}"} --preset password-first --use-case consumer --public-prefix NEXT_PUBLIC_ --non-interactive --json | sed -n '/^{/,$p'
git add zitadel.json .zitadel .gitignore && git -c user.email=check@example.com -c user.name=check commit -qm "Add Zitadel sign-in"

step "zitadel deploy"
"${CLI[@]}" deploy --message "Default configuration" ${SERVER_FLAG[@]+"${SERVER_FLAG[@]}"} --non-interactive --json | sed -n '/^{/,$p'

step "install and build the shop"
pnpm install --silent
pnpm exec next build 2>&1 | tail -12

step "start the shop on :3000"
pnpm exec next start -p 3000 > "$WORK/shop.log" 2>&1 & SHOP=$!
stop_shop() { kill $SHOP 2>/dev/null || true; pids=$(lsof -ti tcp:3000 2>/dev/null || true); [ -n "$pids" ] && kill $pids 2>/dev/null || true; }
trap stop_shop EXIT
for i in $(seq 30); do curl -sf -o /dev/null http://localhost:3000/ && break; sleep 1; done

step "browser: sign up, sign out, sign in"
mkdir -p "$WORK/e2e"; cp "$HERE"/e2e/*.cjs "$WORK/e2e/"; cd "$WORK/e2e"
node -e "require('playwright')" 2>/dev/null || { npm init -y >/dev/null; npm i --silent playwright; npx playwright install chromium; }
EMAIL="shopper+$(date +%s)@example.com"; PW='Shop-Test-2026!pw'
node signup.cjs http://localhost:3000 "$EMAIL" "$PW" "$WORK/out" | grep -E '^---|H1|DIV|HTTP|CONSOLE|FINAL|ACCOUNT'
node signout-in.cjs http://localhost:3000 "$EMAIL" "$PW" "$WORK/out"
step "screenshots in $WORK/out"
