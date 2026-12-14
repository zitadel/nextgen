#!/usr/bin/env bash
# The launcher compiles without the embedded console. No credentials in this step.
set -euo pipefail
tools="$(cd "$(dirname "$0")" && pwd)"
cd "$SOURCE"
export SHA="$(git rev-parse HEAD)"
export VERCEL_GIT_COMMIT_SHA="$SHA"
case "$TARGET" in
  preview) export VERCEL_GIT_COMMIT_REF="cf:pr:$PR" ;;
  qa) export VERCEL_GIT_COMMIT_REF=main ;;
  production) export VERCEL_GIT_COMMIT_REF="refs/tags/$VERSION" ;;
  *) exit 1 ;;
esac
# A local build can target one private service without refreshing the PR lease.
case "${1:-all}" in
  all) units=(public console api gateway) ;;
  public|console|api) units=("$1") ;;
  *) echo "Expected public, console, api or all" >&2; exit 1 ;;
esac
for unit in "${units[@]}"; do
  case "$unit" in
    console)
      addon=""
      if [[ "$TARGET" == preview ]]; then addon=../cloud-console; fi
      CONSOLE_ADDON="$addon" CONSOLE_BASE_PATH=/console/ VERCEL_ENV="cloudflare-$TARGET" \
        pnpm exec turbo run build --filter=@zitadel/console ;;
    api) GOOS=linux GOARCH=amd64 sh apps/cloud/build-launcher.sh ;;
  esac
done
node "$tools/stage.mjs" "${units[@]}"
export PATH="$tools/node_modules/.bin:$PATH"
for unit in "${units[@]}"; do
  if [[ "$unit" == api && "$TARGET" == preview && "${PR:-}" == 4022 && -n "${CF_WASM_BENCH_SHA256:-}" ]]; then
    bash "$tools/wasm/build.sh"
  fi
  if [[ "$unit" == public ]]; then
    node scripts/render-builtin-schemas.mjs --out "$tools/dist/public/public"
    # Generates the docs inputs (OpenAPI, CLI reference, examples) and builds dependencies.
    pnpm exec turbo run typecheck --filter=@zitadel/docs
    node "$tools/build-sites.mjs"
  else
    (cd "$tools/dist/$unit" && cf build)
  fi
  (cd "$tools/dist/$unit" && cf deploy --prebuilt --dry-run)
done
