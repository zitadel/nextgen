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
CONSOLE_BASE_PATH=/console/ pnpm exec turbo run build --filter=@zitadel/console
GOOS=linux GOARCH=amd64 sh apps/cloud/build-launcher.sh
node "$tools/stage.mjs"
node scripts/render-builtin-schemas.mjs --out "$tools/dist/public"
if [[ "$TARGET" == preview ]]; then
  # Generates the docs inputs (OpenAPI, CLI reference, examples) and builds dependencies.
  pnpm exec turbo run typecheck --filter=@zitadel/docs
  node "$tools/build-sites.mjs"
  (cd "$tools/dist/docs-api" && "$tools/node_modules/.bin/cf" deploy --prebuilt --dry-run)
fi
cd "$tools/dist"
export PATH="$tools/node_modules/.bin:$PATH"
cf build
cf deploy --prebuilt --dry-run
